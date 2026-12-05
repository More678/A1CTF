package controllers

import (
	"a1ctf/src/db/models"
	"a1ctf/src/tasks"
	attachmentpool "a1ctf/src/utils/attachment_pool"
	dbtool "a1ctf/src/utils/db_tool"
	i18ntool "a1ctf/src/utils/i18n_tool"
	"a1ctf/src/utils/ristretto_tool"
	"a1ctf/src/webmodels"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/bytedance/sonic"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/nicksnyder/go-i18n/v2/i18n"
)

func UserGetGameChallenges(c *gin.Context) {
	user := c.MustGet("user").(models.User)

	// 管理员前台需要返回所有题目
	if user.Role == models.UserRoleAdmin {
		AdminGetSimpleGameChallenges(c)
		return
	} else {
		game := c.MustGet("game").(models.Game)
		team := c.MustGet("team").(models.Team)

		simpleGameChallenges, err := ristretto_tool.CachedGameSimpleChallenges(game.GameID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, webmodels.ErrorMessage{
				Code:    500,
				Message: i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "FailedToLoadGameChallenges"}),
			})
			return
		}

		// Cache all solves to redis

		solveMap, err := ristretto_tool.CachedSolvedChallengesForGame(game.GameID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, webmodels.ErrorMessage{
				Code:    500,
				Message: i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "FailedToLoadSolves"}),
			})
			return
		}

		solves, ok := solveMap[team.TeamID]
		if !ok {
			solves = make([]models.Solve, 0)
		}

		var solved_challenges []webmodels.UserSimpleGameSolvedChallenge = make([]webmodels.UserSimpleGameSolvedChallenge, 0, len(solves))

		for _, solve := range solves {
			solved_challenges = append(solved_challenges, webmodels.UserSimpleGameSolvedChallenge{
				ChallengeID:   solve.ChallengeID,
				ChallengeName: solve.Challenge.Name,
				SolveTime:     solve.SolveTime,
				Rank:          solve.Rank,
			})
		}

		// 分段得分题目的进度
		partProgress := make([]webmodels.UserPartProgress, 0)
		if err := dbtool.DB().Model(&models.PartSolve{}).
			Select("challenge_id, COUNT(*) AS solved_parts").
			Where("game_id = ? AND team_id = ?", game.GameID, team.TeamID).
			Group("challenge_id").
			Scan(&partProgress).Error; err != nil {
			c.JSON(http.StatusInternalServerError, webmodels.ErrorMessage{
				Code:    500,
				Message: i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "FailedToLoadSolves"}),
			})
			return
		}

		c.JSON(http.StatusOK, gin.H{
			"code": 200,
			"data": gin.H{
				"challenges":        simpleGameChallenges,
				"solved_challenges": solved_challenges,
				"part_progress":     partProgress,
			},
		})
	}
}

func UserGetGameChallenge(c *gin.Context) {
	game := c.MustGet("game").(models.Game)
	team := c.MustGet("team").(models.Team)
	gameChallenge := c.MustGet("game_challenge").(models.GameChallenge)

	// 5. Flag 处理，对于没有 flag 的队伍，需要添加到 flag 创建队列里，先判断是否是动态 Flag
	if gameChallenge.Challenge.FlagType == models.FlagTypeDynamic {
		allFlags, err := ristretto_tool.CachedAllTeamFlags(game.GameID, gameChallenge.ChallengeID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, webmodels.ErrorMessage{
				Code:    500,
				Message: i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "SystemError"}),
			})
			return
		}

		// 缓存不存在，或分段得分题目还缺少某些分段的动态 flag，添加到任务队列
		if teamFlag, exists := allFlags[team.TeamID]; !exists || gameChallenge.JudgeConfig.MissingPartFlags(teamFlag) {
			_ = tasks.NewTeamFlagCreateTask(*gameChallenge.JudgeConfig.FlagTemplate, team.TeamID, game.GameID, gameChallenge.ChallengeID, team.TeamHash, team.TeamName, gameChallenge.Challenge.FlagType, gameChallenge.JudgeConfig.LeetEnabled(), gameChallenge.JudgeConfig.PartFlagTemplates())
		}
	}

	// 动态Flag（附件池）：同步分配，保证本次返回的附件就是该队伍的
	var poolTeamFlag *models.TeamFlag
	if gameChallenge.Challenge.FlagType == models.FlagTypeAttachmentPool {
		pool := attachmentpool.FindPool(gameChallenge.Challenge.Attachments)
		if pool == nil || len(pool.Pool) == 0 {
			c.JSON(http.StatusInternalServerError, webmodels.ErrorMessage{
				Code:    500,
				Message: i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "FailedToLoadChallengeAttachments"}),
			})
			return
		}

		allFlags, err := ristretto_tool.CachedAllTeamFlags(game.GameID, gameChallenge.ChallengeID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, webmodels.ErrorMessage{
				Code:    500,
				Message: i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "SystemError"}),
			})
			return
		}

		if existing, exists := allFlags[team.TeamID]; exists {
			poolTeamFlag = existing
		} else {
			poolTeamFlag, err = attachmentpool.EnsureTeamFlag(dbtool.DB(), game.GameID, gameChallenge.ChallengeID, team.TeamID, team.TeamHash, pool.Pool)
			if err != nil {
				c.JSON(http.StatusInternalServerError, webmodels.ErrorMessage{
					Code:    500,
					Message: i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "SystemError"}),
				})
				return
			}
			ristretto_tool.InvalidateTeamFlags(game.GameID, gameChallenge.ChallengeID)
		}
	}

	// 3. 使用缓存获取附件信息
	userAttachments, err := ristretto_tool.CachedChallengeAttachments(*gameChallenge.Challenge.ChallengeID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, webmodels.ErrorMessage{
			Code:    500,
			Message: i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "FailedToLoadChallengeAttachments"}),
		})
		return
	}

	// 附件池：把池替换成分配给该队伍的文件（以静态文件形式返回）；条目已被删除时保留 ATTACHMENTPOOR 类型且不带文件，前端显示"附件已移除"
	if poolTeamFlag != nil {
		pool := attachmentpool.FindPool(gameChallenge.Challenge.Attachments)
		teamAttachments := make([]webmodels.UserAttachmentConfig, 0, len(userAttachments))
		for _, attach := range userAttachments {
			if attach.AttachType != models.AttachmentTypeAttachmentPool {
				teamAttachments = append(teamAttachments, attach)
				continue
			}
			personal := webmodels.UserAttachmentConfig{
				AttachName: attach.AttachName,
				AttachType: models.AttachmentTypeAttachmentPool,
			}
			if entry := attachmentpool.EntryForFlag(pool.Pool, poolTeamFlag.FlagContent); entry != nil {
				fileID := entry.FileID
				personal.AttachType = models.AttachmentTypeStaticFile
				personal.AttachHash = &fileID
			}
			teamAttachments = append(teamAttachments, personal)
		}
		userAttachments = teamAttachments
	}

	// 4. 使用缓存获取可见提示
	visibleHints, err := ristretto_tool.CachedChallengeVisibleHints(game.GameID, gameChallenge.ChallengeID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, webmodels.ErrorMessage{
			Code:    500,
			Message: i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "FailedToLoadChallengeHints"}),
		})
		return
	}

	// 定时放出：缓存里只按 Visible 过滤，放出时间必须在每次请求时按当前时间在服务端判断，
	// 未到时间的 hint 不下发内容，只返回数量和最近放出时间
	releasedHints, pendingHintCount, nextHintReleaseTime := visibleHints.SplitByRelease(time.Now())

	result := webmodels.UserDetailGameChallenge{
		ChallengeID:         *gameChallenge.Challenge.ChallengeID,
		ChallengeName:       gameChallenge.Challenge.Name,
		Description:         gameChallenge.Challenge.Description,
		TotalScore:          gameChallenge.TotalScore,
		CurScore:            gameChallenge.CurScore,
		Hints:               releasedHints,
		PendingHintCount:    pendingHintCount,
		NextHintReleaseTime: nextHintReleaseTime,
		BelongStage:         gameChallenge.BelongStage,
		SolveCount:          gameChallenge.SolveCount,
		Category:            gameChallenge.Challenge.Category,
		Attachments:         userAttachments,
		ContainerType:       gameChallenge.Challenge.ContainerType,
		ContainerStatus:     models.NoContainer,
		ContainerExpireTime: nil,
		Visible:             gameChallenge.Visible,
	}

	// 6. 容器状态处理 - 使用短时缓存（200ms）平衡性能和实时性
	containers, err := ristretto_tool.CachedContainerStatus(game.GameID, *gameChallenge.Challenge.ChallengeID, team.TeamID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, webmodels.ErrorMessage{
			Code:    500,
			Message: i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "FailedToLoadContainers"}),
		})
		return
	}

	if len(containers) > 1 {
		c.JSON(http.StatusInternalServerError, webmodels.ErrorMessage{
			Code:    500,
			Message: i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "FailedToLoadContainers"}),
		})
		return
	}

	result.Containers = make([]webmodels.ExposePortInfo, 0, len(*gameChallenge.Challenge.ContainerConfig))
	for _, container := range *gameChallenge.Challenge.ContainerConfig {
		tempConfig := webmodels.ExposePortInfo{
			ContainerName:  container.Name,
			ContainerPorts: make(models.ExposePorts, 0),
		}

		if len(containers) == 1 {
			for _, container_expose := range containers[0].ContainerExposeInfos {
				if container_expose.ContainerName == container.Name {
					tempConfig.ContainerPorts = append(tempConfig.ContainerPorts, container_expose.ExposePorts...)
				}
			}
		}

		result.Containers = append(result.Containers, tempConfig)
	}

	if len(containers) > 0 {
		result.ContainerStatus = containers[0].ContainerStatus
		result.ContainerExpireTime = &containers[0].ExpireTime
	} else {
		result.ContainerStatus = models.NoContainer
		result.ContainerExpireTime = nil
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 200,
		"data": result,
	})
}

func UserGameChallengeSubmitFlag(c *gin.Context) {
	game := c.MustGet("game").(models.Game)
	team := c.MustGet("team").(models.Team)
	user := c.MustGet("user").(models.User)
	gameChallenge := c.MustGet("game_challenge").(models.GameChallenge)

	payload := *c.MustGet("payload").(*webmodels.UserSubmitFlagPayload)

	// 2. 使用缓存检查是否已解决
	hasSolved, err := ristretto_tool.CachedTeamSolveStatus(game.GameID, team.TeamID, gameChallenge.ChallengeID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, webmodels.ErrorMessage{
			Code:    500,
			Message: i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "FailedToCheckSolveStatus"}),
		})
		return
	}

	if hasSolved {
		c.JSON(http.StatusBadRequest, webmodels.ErrorMessage{
			Code:    400,
			Message: i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "YouHaveAlreadySolvedThisChallenge"}),
		})
		return
	}

	clientIP := c.ClientIP()

	// 插入 Judge 队列
	newJudge := models.Judge{
		IngameID:     gameChallenge.IngameID,
		GameID:       game.GameID,
		ChallengeID:  *gameChallenge.Challenge.ChallengeID,
		TeamID:       team.TeamID,
		JudgeType:    gameChallenge.JudgeConfig.JudgeType,
		JudgeStatus:  models.JudgeQueueing,
		SubmiterID:   user.UserID,
		JudgeID:      uuid.NewString(),
		JudgeTime:    time.Now().UTC(),
		JudgeContent: payload.FlagContent,
		SubmiterIP:   &clientIP,
	}

	// 判断是否是动态 Flag 或动态Flag（附件池），如果是就从 teamFlag 的 map 缓存中拿 flag
	if gameChallenge.Challenge.FlagType == models.FlagTypeDynamic || gameChallenge.Challenge.FlagType == models.FlagTypeAttachmentPool {
		teamFlagMap, err := ristretto_tool.CachedAllTeamFlags(game.GameID, gameChallenge.ChallengeID)
		teamFlag, exsist := teamFlagMap[team.TeamID]
		if !exsist || err != nil {
			c.JSON(http.StatusInternalServerError, webmodels.ErrorMessage{
				Code:    500,
				Message: i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "FailedToGetTeamFlag"}),
			})
			return
		}
		newJudge.FlagID = &teamFlag.FlagID
	} else {
		newJudge.FlagID = nil
	}

	challengeIDStr := strconv.FormatInt(gameChallenge.ChallengeID, 10)

	if err := dbtool.DB().Create(&newJudge).Error; err != nil {
		// 记录失败日志
		tasks.LogUserOperationWithError(c, models.ActionSubmitFlag, models.ResourceTypeChallenge, &challengeIDStr, map[string]interface{}{
			"game_id":        game.GameID,
			"team_id":        team.TeamID,
			"user_id":        user.UserID,
			"ingame_id":      gameChallenge.IngameID,
			"challenge_id":   gameChallenge.Challenge.ChallengeID,
			"challenge_name": gameChallenge.Challenge.Name,
			"flag_content":   payload.FlagContent,
		}, err)

		c.JSON(http.StatusInternalServerError, webmodels.ErrorMessage{
			Code:    500,
			Message: i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "SystemError"}),
		})
		return
	}

	if game.EndTime.After(time.Now().UTC()) {
		// 比赛结束前启动一个检查作弊任务
		tasks.NewFlagAntiCheatTask(newJudge)
	}

	tasks.LogUserOperation(c, models.ActionSubmitFlag, models.ResourceTypeChallenge, &challengeIDStr, map[string]interface{}{
		"game_id":        game.GameID,
		"team_id":        team.TeamID,
		"user_id":        user.UserID,
		"ingame_id":      gameChallenge.IngameID,
		"challenge_id":   gameChallenge.Challenge.ChallengeID,
		"challenge_name": gameChallenge.Challenge.Name,
		"judge_id":       newJudge.JudgeID,
		"flag_content":   payload.FlagContent, // 只记录前50个字符
	})

	// dbtool.DB().Model(&models.Judge{}).Preload("TeamFlag").Where("judge_id = ?", newJudge.JudgeID).First(&newJudge)

	// err = tasks.NewJudgeFlagTask(newJudge)
	// if err != nil {
	// 	c.JSON(http.StatusBadRequest, webmodels.ErrorMessage{
	// 		Code:    400,
	// 		Message: "You have a judge in queue, please wait for a moment",
	// 	})
	// 	return
	// }

	c.JSON(http.StatusOK, gin.H{
		"code": 200,
		"data": gin.H{
			"judge_id": newJudge.JudgeID,
		},
	})
}

func UserGameGetJudgeResult(c *gin.Context) {
	_ = c.MustGet("game").(models.Game)
	team := c.MustGet("team").(models.Team)

	judgeIDStr := c.Param("judge_id")

	if _, err := uuid.Parse(judgeIDStr); err != nil {
		c.JSON(http.StatusBadRequest, webmodels.ErrorMessage{
			Code:    400,
			Message: i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "InvalidJudgeID"}),
		})
		c.Abort()
		return
	}

	// 使用缓存获取判题结果，减少高频查询的数据库压力
	judge, err := ristretto_tool.CachedJudgeResult(judgeIDStr, team.TeamID)
	if err != nil {
		if err.Error() == "judge not found" {
			c.JSON(http.StatusNotFound, webmodels.ErrorMessage{
				Code:    404,
				Message: i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "JudgeNotFound"}),
			})
		} else {
			c.JSON(http.StatusInternalServerError, webmodels.ErrorMessage{
				Code:    500,
				Message: i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "FailedToLoadJudge"}),
			})
		}
		return
	}

	data := gin.H{
		"judge_id":     judge.JudgeID,
		"judge_status": judge.JudgeStatus,
	}
	// 分段得分题目：返回命中的分段和进度
	if judge.JudgeStatus == models.JudgeAC && strings.HasPrefix(judge.JudgeResult, "{") {
		var partResult models.JudgePartResult
		if err := sonic.UnmarshalString(judge.JudgeResult, &partResult); err == nil && partResult.PartID != "" {
			data["part_result"] = partResult
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 200,
		"data": data,
	})
}
