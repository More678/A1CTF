package tasks

import (
	"a1ctf/src/db/models"
	dbtool "a1ctf/src/utils/db_tool"
	judgescript "a1ctf/src/utils/judge_script"
	"context"
	"errors"
	"fmt"

	"a1ctf/src/utils/zaphelper"

	"github.com/hibiken/asynq"
	"github.com/vmihailenco/msgpack/v5"
	"go.uber.org/zap"
	"gorm.io/gorm"

	k8stool "a1ctf/src/utils/k8s_tool"
)

type ContainerFailedPayload struct {
	Container models.Container
	PodStatus k8stool.PodStatusDecision
}

func NewContainerStartTask(data models.Container) error {
	payload, err := msgpack.Marshal(data)
	if err != nil {
		return err
	}

	task := asynq.NewTask(TypeStartContainer, payload)
	_, err = client.Enqueue(task, asynq.TaskID(fmt.Sprintf("container_start_for_%d_%d", data.TeamID, data.InGameID)))
	return err
}

func NewContainerStopTask(data models.Container) error {
	payload, err := msgpack.Marshal(data)
	if err != nil {
		return err
	}

	task := asynq.NewTask(TypeStopContainer, payload)
	_, err = client.Enqueue(task, asynq.TaskID(fmt.Sprintf("container_stop_for_%d_%d", data.TeamID, data.InGameID)))
	return err
}

func NewContainerFailedTask(data models.Container, podStatus k8stool.PodStatusDecision) error {
	payload, err := msgpack.Marshal(ContainerFailedPayload{
		Container: data,
		PodStatus: podStatus,
	})
	if err != nil {
		return err
	}

	task := asynq.NewTask(TypeContainerFailedOperation, payload)
	_, err = client.Enqueue(task, asynq.TaskID(fmt.Sprintf("container_failed_for_%d_%d", data.TeamID, data.InGameID)))
	return err
}

// StaticContainerFlag 静态Flag题目的flag：比赛题目评测配置中的flag模板
func StaticContainerFlag(inGameID int64) (string, error) {
	var gc models.GameChallenge
	if err := dbtool.DB().Select("judge_config").Where("ingame_id = ?", inGameID).First(&gc).Error; err != nil {
		return "", err
	}
	if gc.JudgeConfig == nil || gc.JudgeConfig.FlagTemplate == nil {
		return "", nil
	}
	return *gc.JudgeConfig.FlagTemplate, nil
}

// containerByID 按 container_id 更新容器。不用 Model(&task)：任务里带着 TeamFlag、Challenge 等关联对象，
// GORM 更新时会尝试一并保存它们
func containerByID(containerID string) *gorm.DB {
	return dbtool.DB().Model(&models.Container{}).Where("container_id = ?", containerID)
}

func HandleContainerStartTask(ctx context.Context, t *asynq.Task) error {
	var task models.Container
	if err := msgpack.Unmarshal(t.Payload(), &task); err != nil {
		return fmt.Errorf("json.Unmarshal failed: %v: %w", err, asynq.SkipRetry)
	}

	// 静态Flag的容器没有队伍flag，使用比赛题目当前的静态flag（定时任务重启容器时也走这里）。
	// 不要写回 task.TeamFlag：没有 flag_id 的关联对象会在下面更新容器状态时被 GORM 当成新记录插入 team_flags，
	// 外键不成立导致更新失败，任务一直重试
	flagContent := task.TeamFlag.FlagContent
	partFlags := task.TeamFlag.PartFlags
	if task.FlagID == nil {
		flag, err := StaticContainerFlag(task.InGameID)
		if err != nil {
			zaphelper.Logger.Warn("load static flag for container failed", zap.Error(err), zap.Int64("ingame_id", task.InGameID))
		}
		flagContent = flag
		partFlags = nil
	}

	// 自定义环境变量支持和 flag 模板相同的模板变量，队伍名称从数据库读取
	var team models.Team
	if err := dbtool.DB().Select("team_name").Where("team_id = ?", task.TeamID).First(&team).Error; err != nil {
		zaphelper.Logger.Warn("load team name for container env failed", zap.Error(err), zap.Int64("team_id", task.TeamID))
	}
	containers := renderContainerEnv(task.ContainerConfig, map[string]string{
		"team_hash": task.TeamHash,
		"team_name": team.TeamName,
		"game_id":   fmt.Sprintf("%d", task.GameID),
	})

	podInfo := k8stool.PodInfo{
		Name:       fmt.Sprintf("cl-%d-%s", task.InGameID, task.TeamHash),
		TeamHash:   task.TeamHash,
		Containers: containers,
		Labels: map[string]string{
			"team_hash": task.TeamHash,
			"ingame_id": fmt.Sprintf("%d", task.InGameID),
		},
		Flag:         flagContent,
		ExtraFlagEnv: judgescript.PartFlagEnv(partFlags),
		AllowWAN:     task.Challenge.AllowWAN,
		AllowDNS:     task.Challenge.AllowDNS,
	}

	err := k8stool.CreatePod(&podInfo)
	if errors.Is(err, k8stool.ErrPodTerminating) {
		// 旧 Pod 删除完之后再建，不要把容器标记为关闭
		return err
	}
	if err != nil {
		// 记录容器创建失败日志
		LogContainerOperation(nil, nil, models.ActionContainerStarting, task.ContainerID, map[string]interface{}{
			"game_id":               task.GameID,
			"team_id":               task.TeamID,
			"team_hash":             task.TeamHash,
			"challenge_name":        task.ChallengeName,
			"ingame_id":             task.InGameID,
			"pod_name":              podInfo.Name,
			"container_id":          task.ContainerID,
			"container_expose_info": task.ContainerExposeInfos,
		}, err)
		zaphelper.Logger.Error("CreatePod", zap.Error(err), zap.Any("task", task))
		// 强制关闭
		containerByID(task.ContainerID).Update("container_status", models.ContainerStopping)
		return fmt.Errorf("CreatePod %+v error: %v", task, err)
	} else {
		task.ContainerStatus = models.ContainerStarting
		if err := containerByID(task.ContainerID).Update("container_status", task.ContainerStatus).Error; err != nil {
			LogContainerOperation(nil, nil, models.ActionContainerStarting, task.ContainerID, map[string]interface{}{
				"game_id":               task.GameID,
				"team_id":               task.TeamID,
				"team_hash":             task.TeamHash,
				"challenge_name":        task.ChallengeName,
				"ingame_id":             task.InGameID,
				"pod_name":              podInfo.Name,
				"container_id":          task.ContainerID,
				"container_expose_info": task.ContainerExposeInfos,
			}, err)
			return fmt.Errorf("failed to update container status: %v", err)
		}
	}

	return nil
}

func HandleContainerStopTask(ctx context.Context, t *asynq.Task) error {
	var task models.Container
	if err := msgpack.Unmarshal(t.Payload(), &task); err != nil {
		return fmt.Errorf("json.Unmarshal failed: %v: %w", err, asynq.SkipRetry)
	}

	podInfo := k8stool.PodInfo{
		Name:       fmt.Sprintf("cl-%d-%s", task.InGameID, task.TeamHash),
		TeamHash:   task.TeamHash,
		Containers: task.ContainerConfig,
		Labels: map[string]string{
			"team_hash": task.TeamHash,
			"ingame_id": fmt.Sprintf("%d", task.InGameID),
		},
		Flag:         task.TeamFlag.FlagContent,
		ExtraFlagEnv: judgescript.PartFlagEnv(task.TeamFlag.PartFlags),
		AllowWAN:     task.Challenge.AllowWAN,
		AllowDNS:     task.Challenge.AllowDNS,
	}

	flatPorts := make([]int32, 0)

	for _, port := range task.ContainerExposeInfos {
		for _, port2 := range port.ExposePorts {
			flatPorts = append(flatPorts, port2.Port)
		}
	}

	err := k8stool.DeletePod(&podInfo, flatPorts)
	if err != nil {
		LogContainerOperation(nil, nil, models.ActionContainerStopping, task.ContainerID, map[string]interface{}{
			"game_id":               task.GameID,
			"team_id":               task.TeamID,
			"team_hash":             task.TeamHash,
			"challenge_name":        task.ChallengeName,
			"ingame_id":             task.InGameID,
			"pod_name":              podInfo.Name,
			"container_id":          task.ContainerID,
			"container_expose_info": task.ContainerExposeInfos,
		}, err)
		return fmt.Errorf("DeletePod %+v error: %v", task, err)
	} else {
		if err := containerByID(task.ContainerID).Updates(map[string]interface{}{
			"container_status": models.ContainerStopped,
		}).Error; err != nil {
			LogContainerOperation(nil, nil, models.ActionContainerStopping, task.ContainerID, map[string]interface{}{
				"game_id":               task.GameID,
				"team_id":               task.TeamID,
				"team_hash":             task.TeamHash,
				"challenge_name":        task.ChallengeName,
				"ingame_id":             task.InGameID,
				"pod_name":              podInfo.Name,
				"container_id":          task.ContainerID,
				"container_expose_info": task.ContainerExposeInfos,
			}, err)
			return fmt.Errorf("failed to update container status: %v", err)
		}
	}

	LogContainerOperation(nil, nil, models.ActionContainerStopped, task.ContainerID, map[string]interface{}{
		"game_id":               task.GameID,
		"team_id":               task.TeamID,
		"team_hash":             task.TeamHash,
		"challenge_name":        task.ChallengeName,
		"ingame_id":             task.InGameID,
		"pod_name":              podInfo.Name,
		"container_id":          task.ContainerID,
		"container_expose_info": task.ContainerExposeInfos,
	}, nil)

	return nil
}

func HandleContainerFailedTask(ctx context.Context, t *asynq.Task) error {
	var payload ContainerFailedPayload
	if err := msgpack.Unmarshal(t.Payload(), &payload); err != nil {
		return fmt.Errorf("json.Unmarshal failed: %v: %w", err, asynq.SkipRetry)
	}

	task := payload.Container
	podStatus := payload.PodStatus

	podInfo := k8stool.PodInfo{
		Name:       fmt.Sprintf("cl-%d-%s", task.InGameID, task.TeamHash),
		TeamHash:   task.TeamHash,
		Containers: task.ContainerConfig,
		Labels: map[string]string{
			"team_hash": task.TeamHash,
			"ingame_id": fmt.Sprintf("%d", task.InGameID),
		},
		Flag:         task.TeamFlag.FlagContent,
		ExtraFlagEnv: judgescript.PartFlagEnv(task.TeamFlag.PartFlags),
		AllowWAN:     task.Challenge.AllowWAN,
		AllowDNS:     task.Challenge.AllowDNS,
	}

	flatPorts := make([]int32, 0)

	for _, port := range task.ContainerExposeInfos {
		for _, port2 := range port.ExposePorts {
			flatPorts = append(flatPorts, port2.Port)
		}
	}

	err := k8stool.DeletePod(&podInfo, flatPorts)
	if err != nil {
		LogContainerOperation(nil, nil, models.ActionContainerFailed, task.ContainerID, map[string]interface{}{
			"game_id":               task.GameID,
			"team_id":               task.TeamID,
			"team_hash":             task.TeamHash,
			"challenge_name":        task.ChallengeName,
			"ingame_id":             task.InGameID,
			"pod_name":              podInfo.Name,
			"container_id":          task.ContainerID,
			"container_expose_info": task.ContainerExposeInfos,
		}, err)
		return fmt.Errorf("DeletePod %+v error: %v", task, err)
	} else {
		if err := containerByID(task.ContainerID).Updates(map[string]interface{}{
			"container_status": models.ContainerError,
		}).Error; err != nil {
			LogContainerOperation(nil, nil, models.ActionContainerFailed, task.ContainerID, map[string]interface{}{
				"game_id":               task.GameID,
				"team_id":               task.TeamID,
				"team_hash":             task.TeamHash,
				"challenge_name":        task.ChallengeName,
				"ingame_id":             task.InGameID,
				"pod_name":              podInfo.Name,
				"container_id":          task.ContainerID,
				"container_expose_info": task.ContainerExposeInfos,
			}, err)
			return fmt.Errorf("failed to update container status: %v", err)
		}
	}

	LogContainerOperation(nil, nil, models.ActionContainerFailed, task.ContainerID, map[string]interface{}{
		"game_id":               task.GameID,
		"team_id":               task.TeamID,
		"team_hash":             task.TeamHash,
		"challenge_name":        task.ChallengeName,
		"ingame_id":             task.InGameID,
		"pod_name":              podInfo.Name,
		"container_id":          task.ContainerID,
		"container_expose_info": task.ContainerExposeInfos,
		"reason":                podStatus.Message,
	}, fmt.Errorf("failed to open container"))

	return nil
}
