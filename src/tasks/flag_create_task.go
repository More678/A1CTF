package tasks

import (
	"a1ctf/src/db/models"
	dbtool "a1ctf/src/utils/db_tool"
	"a1ctf/src/utils/general"
	"a1ctf/src/utils/ristretto_tool"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"time"

	"a1ctf/src/utils/zaphelper"

	"github.com/hibiken/asynq"
	"github.com/vmihailenco/msgpack/v5"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

type CreateTeamFlagPayload struct {
	FlagTemplate string
	TeamID       int64
	GameID       int64
	ChallengeID  int64
	TeamHash     string
	TeamName     string
	FlagType     models.FlagType
	// NoLeet 关闭 leet 变换。用反向的字段，旧版本入队的任务解码后为 false，保持原来的行为
	NoLeet bool
	// PartTemplates 分段得分题目各分段的动态 flag 模板（分段 id -> 模板）
	PartTemplates map[string]string
}

func NewTeamFlagCreateTask(flagTemplate string, teamID int64, gameID int64, challengeID int64, teamHash string, teamName string, flagType models.FlagType, leet bool, partTemplates map[string]string) error {
	payload, err := msgpack.Marshal(CreateTeamFlagPayload{FlagTemplate: flagTemplate, TeamID: teamID, GameID: gameID, ChallengeID: challengeID, TeamHash: teamHash, TeamName: teamName, FlagType: flagType, NoLeet: !leet, PartTemplates: partTemplates})
	if err != nil {
		return err
	}

	task := asynq.NewTask(TypeNewTeamFlag, payload)
	// taskID 防止同一队伍重复创建任务
	_, err = client.Enqueue(task, asynq.TaskID(teamFlagTaskID(flagTemplate, teamID, gameID, challengeID, leet, partTemplates)),
		asynq.MaxRetry(100),
		asynq.Timeout(10*time.Second),
	)

	return err
}

// teamFlagTaskID 任务 ID 带上 flag 配置（模板、分段模板、leet）的摘要。
// 失败归档或还在重试的任务会一直占着自己的 ID，只用队伍和题目做 ID 时，管理员改好 flag 模板后新任务入不了队，
// 队伍一直拿不到 flag；配置变了 ID 也跟着变，新任务按新配置生成
func teamFlagTaskID(flagTemplate string, teamID, gameID, challengeID int64, leet bool, partTemplates map[string]string) string {
	ids := make([]string, 0, len(partTemplates))
	for id := range partTemplates {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	h := sha256.New()
	fmt.Fprintf(h, "%s\x00%t", flagTemplate, leet)
	for _, id := range ids {
		fmt.Fprintf(h, "\x00%s=%s", id, partTemplates[id])
	}
	return fmt.Sprintf("teamFlag_create_%d_%d_%d_%s", teamID, gameID, challengeID, hex.EncodeToString(h.Sum(nil))[:12])
}

// generateUniqueFlag 按模板生成一个本题内没有用过的 flag，生成后加入 used
func generateUniqueFlag(p *CreateTeamFlagPayload, template string, used map[string]struct{}) (string, error) {
	for try := 0; try < 100; try++ {
		flag := general.ProcessFlag(template, map[string]string{
			"team_id":      fmt.Sprintf("%d", p.TeamID),
			"game_id":      fmt.Sprintf("%d", p.GameID),
			"challenge_id": fmt.Sprintf("%d", p.ChallengeID),
			"team_hash":    p.TeamHash,
			"team_name":    p.TeamName,
		}, p.FlagType == models.FlagTypeDynamic && !p.NoLeet)

		if _, exists := used[flag]; exists {
			continue
		}
		used[flag] = struct{}{}
		return flag, nil
	}
	return "", fmt.Errorf("[TeamID: %d, GameID: %d, ChallengeID: %d] leet space don't enough for template %s %w", p.TeamID, p.GameID, p.ChallengeID, template, asynq.SkipRetry)
}

// usedFlags 本比赛本题目下已经分配出去的所有 flag（包括各分段的 flag）
func usedFlags(tx *gorm.DB, gameID, challengeID int64) (map[string]struct{}, error) {
	var rows []models.TeamFlag
	if err := tx.Model(&models.TeamFlag{}).Select("flag_content", "part_flags").Where("game_id = ? AND challenge_id = ?", gameID, challengeID).Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("failed to get flags: %w", err)
	}
	used := make(map[string]struct{}, len(rows))
	for _, r := range rows {
		used[r.FlagContent] = struct{}{}
		for _, f := range r.PartFlags {
			used[f] = struct{}{}
		}
	}
	return used, nil
}

// fillPartFlags 为还没有 flag 的分段生成 flag，返回是否有新增
func fillPartFlags(p *CreateTeamFlagPayload, partFlags *models.PartFlags, used map[string]struct{}) (bool, error) {
	ids := make([]string, 0, len(p.PartTemplates))
	for id := range p.PartTemplates {
		ids = append(ids, id)
	}
	slices.Sort(ids)

	changed := false
	for _, id := range ids {
		if (*partFlags)[id] != "" {
			continue
		}
		flag, err := generateUniqueFlag(p, p.PartTemplates[id], used)
		if err != nil {
			return changed, err
		}
		if *partFlags == nil {
			*partFlags = make(models.PartFlags)
		}
		(*partFlags)[id] = flag
		changed = true
	}
	return changed, nil
}

func HandleTeamCreateTask(ctx context.Context, t *asynq.Task) error {
	var p CreateTeamFlagPayload
	if err := msgpack.Unmarshal(t.Payload(), &p); err != nil {
		return fmt.Errorf("json.Unmarshal failed: %v: %w", err, asynq.SkipRetry)
	}

	logFields := []zap.Field{zap.Int64("team_id", p.TeamID), zap.Int64("game_id", p.GameID), zap.Int64("challenge_id", p.ChallengeID)}
	// 同一比赛同一题目的 flag 生成串行执行：读出已用 flag 到写入之间不会有别的队伍插进来，保证 flag 不重复
	err := dbtool.DB().Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?))", fmt.Sprintf("team_flag:%d:%d", p.GameID, p.ChallengeID)).Error; err != nil {
			return err
		}

		used, err := usedFlags(tx, p.GameID, p.ChallengeID)
		if err != nil {
			return err
		}

		var existingFlag models.TeamFlag
		result := tx.Where("team_id = ? AND game_id = ? AND challenge_id = ?", p.TeamID, p.GameID, p.ChallengeID).First(&existingFlag)
		if result.Error == nil {
			// 已经有 FLAG：分段题目后来新增了分段 flag 模板时，补齐缺少的分段 flag
			partChanged, err := fillPartFlags(&p, &existingFlag.PartFlags, used)
			if err != nil {
				zaphelper.Logger.Error("Failed to create part flags for team", append(logFields, zap.Error(err))...)
				return err
			}
			if !partChanged {
				// 已经有 flag 且分段 flag 齐全，正常结束（不要进归档，否则同一 TaskID 之后无法再入队补齐分段 flag）
				return nil
			}
			if err := tx.Model(&existingFlag).Update("part_flags", existingFlag.PartFlags).Error; err != nil {
				return fmt.Errorf("failed to update part flags: %w", err)
			}
			zaphelper.Logger.Info("Successfully created part flags for team", logFields...)
			return nil
		}
		if !errors.Is(result.Error, gorm.ErrRecordNotFound) {
			return fmt.Errorf("failed to get team flag: %w", result.Error)
		}

		flag, err := generateUniqueFlag(&p, p.FlagTemplate, used)
		if err != nil {
			zaphelper.Logger.Error("Failed to create flag for team", append(logFields, zap.Error(err))...)
			return err
		}

		var partFlags models.PartFlags
		if _, err := fillPartFlags(&p, &partFlags, used); err != nil {
			zaphelper.Logger.Error("Failed to create part flags for team", append(logFields, zap.Error(err))...)
			return err
		}

		if err := tx.Create(&models.TeamFlag{
			GameID:      p.GameID,
			ChallengeID: p.ChallengeID,
			TeamID:      p.TeamID,
			FlagContent: flag,
			PartFlags:   partFlags,
		}).Error; err != nil {
			return fmt.Errorf("failed to create flag: %w", err)
		}
		zaphelper.Logger.Info("Successfully created flag for team", logFields...)
		return nil
	})

	// 提交之后再清缓存，避免缓存读到提交前的数据
	if err == nil {
		ristretto_tool.InvalidateTeamFlags(p.GameID, p.ChallengeID)
	}
	return err
}
