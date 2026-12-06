package jobs

import (
	"a1ctf/src/db/models"
	"a1ctf/src/tasks"
	dbtool "a1ctf/src/utils/db_tool"
	judgescript "a1ctf/src/utils/judge_script"
	a1locks "a1ctf/src/utils/locks"
	noticetool "a1ctf/src/utils/notice_tool"
	"a1ctf/src/utils/zaphelper"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// evaluateJudge 判断提交内容是否正确。返回 error 表示评测本身出错（记为 JudgeError）。
// 分段得分题目判对时 part 为命中的分段 id。
func evaluateJudge(judge *models.Judge) (correct bool, part string, err error) {
	judgeConfig := judge.GameChallenge.JudgeConfig
	if judgeConfig == nil {
		return false, "", fmt.Errorf("judge config is missing for game %d challenge %d", judge.GameID, judge.ChallengeID)
	}

	switch judge.JudgeType {
	case models.JudgeTypeDynamic:
		switch judge.Challenge.FlagType {
		case models.FlagTypeDynamic, models.FlagTypeAttachmentPool:
			// 动态（含附件池）和TeamFlag库里的比较
			if judge.FlagID == nil {
				return false, "", fmt.Errorf("team flag is missing")
			}
			return judge.JudgeContent == judge.TeamFlag.FlagContent, "", nil
		case models.FlagTypeStatic:
			// 静态直接比较
			if judgeConfig.FlagTemplate == nil {
				return false, "", fmt.Errorf("flag template is missing")
			}
			return judge.JudgeContent == *judgeConfig.FlagTemplate, "", nil
		default:
			return false, "", fmt.Errorf("unknown flag type: %s", judge.Challenge.FlagType)
		}
	case models.JudgeTypeScript:
		if judgeConfig.JudgeScript == nil {
			return false, "", fmt.Errorf("judge script is missing")
		}

		ctx := judgescript.Context{
			Flag:        judge.JudgeContent,
			TeamID:      judge.TeamID,
			TeamName:    judge.Team.TeamName,
			TeamHash:    judge.Team.TeamHash,
			GameID:      judge.GameID,
			ChallengeID: judge.ChallengeID,
			SubmitterID: judge.SubmiterID,
		}
		if judge.FlagID != nil {
			ctx.TeamFlag = judge.TeamFlag.FlagContent
			ctx.PartFlags = judge.TeamFlag.PartFlags
		}
		if judgeConfig.FlagTemplate != nil {
			ctx.FlagTemplate = *judgeConfig.FlagTemplate
		}
		// 动态Flag（附件池）题目：本队分到的池项 flag 就是 TeamFlag
		if judge.Challenge.FlagType == models.FlagTypeAttachmentPool && judge.FlagID != nil {
			ctx.PoolFlag = judge.TeamFlag.FlagContent
		}

		result, err := judgescript.Run(*judgeConfig.JudgeScript, ctx, judgescript.DefaultTimeout)
		for _, line := range result.Logs {
			zaphelper.Logger.Info("Judge script console",
				zap.Int64("game_id", judge.GameID),
				zap.Int64("challenge_id", judge.ChallengeID),
				zap.String("judge_id", judge.JudgeID),
				zap.String("log", line))
		}
		if err != nil {
			return false, "", fmt.Errorf("judge script error (game %d challenge %d): %w", judge.GameID, judge.ChallengeID, err)
		}
		return result.Correct, result.Part, nil
	default:
		return false, "", fmt.Errorf("unknown judge type: %s", judge.JudgeType)
	}
}

func processQueueingJudge(judge *models.Judge) error {
	flagCorrect, part, err := evaluateJudge(judge)
	if err != nil {
		judge.JudgeStatus = models.JudgeError
		return err
	}

	if !flagCorrect {
		judge.JudgeStatus = models.JudgeWA
		return nil
	}

	// 练习模式下阶段结束后的提交：只告诉选手答对了，不写解题记录，不影响排行榜、解出人数和一二三血
	if isPracticeJudge(judge) {
		judge.JudgeStatus = models.JudgeAC
		return nil
	}

	if part != "" {
		return acceptPartJudge(judge, part)
	}
	return acceptJudge(judge)
}

// isPracticeJudge 比赛进行中、题目所属阶段已经结束时的提交（只有开启练习模式才能提交）。
// 比赛结束后的提交照常写入解题记录，它们不在比赛时间内，本来就不计分
func isPracticeJudge(judge *models.Judge) bool {
	return judge.JudgeTime.Before(judge.Game.EndTime) && judge.Game.StageEnded(judge.GameChallenge.BelongStage, judge.JudgeTime)
}

// acceptJudge 处理判对之后的流程：写入 Solve、计算排名、一二三血公告
func acceptJudge(judge *models.Judge) error {
	// 如果是系统管理员队伍，不插入 Solves，防止影响积分榜
	if judge.Team.TeamType == models.TeamTypeAdmin {
		judge.JudgeStatus = models.JudgeAC
		return nil
	}

	// 获取写锁, 防止与重算题目Rank的任务冲突
	a1locks.RankRWLock.Lock()
	defer a1locks.RankRWLock.Unlock()

	return insertSolve(judge, true)
}

// insertSolve 写入一条完整解出记录（调用方需持有 RankRWLock），announceBlood 为 false 时不发一二三血公告
func insertSolve(judge *models.Judge, announceBlood bool) error {
	// 查询已经解出来的人
	var solves []models.Solve
	if err := dbtool.DB().Where("game_id = ? AND challenge_id = ? AND solve_time >= ? AND solve_time <= ? AND solve_status = ?", judge.GameID, judge.ChallengeID, judge.Game.StartTime, judge.Game.EndTime, models.SolveCorrect).Preload("Team").Find(&solves).Error; err != nil {
		judge.JudgeStatus = models.JudgeError
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			// 记录错误
			tasks.LogJudgeOperation(nil, nil, models.ActionJudge, judge.JudgeID, map[string]interface{}{
				"team_id": judge.TeamID,
				"game_id": judge.GameID,
				"judge":   judge,
			}, err)
		}
		return fmt.Errorf("database error: %w data: %+v", err, judge)
	}

	// 过滤被封禁的队伍
	solves = filterValidSolves(solves)

	newSolve := models.Solve{
		IngameID:    judge.IngameID,
		JudgeID:     judge.JudgeID,
		SolveID:     uuid.NewString(),
		GameID:      judge.GameID,
		ChallengeID: judge.ChallengeID,
		TeamID:      judge.TeamID,
		SolveStatus: models.SolveCorrect,
		SolveTime:   time.Now().UTC(),
		SolverID:    judge.SubmiterID,
		Rank:        int32(len(solves) + 1),
	}

	if err := dbtool.DB().Create(&newSolve).Error; err != nil {
		judge.JudgeStatus = models.JudgeError
		return fmt.Errorf("database error: %w data: %+v", err, judge)
	}

	// 隐藏队伍不发一二三血公告
	if announceBlood && newSolve.Rank <= 3 && !judge.Team.Hidden {
		var solveDetail = models.Solve{}

		if err := dbtool.DB().Where("solve_id = ?", newSolve.SolveID).Preload("Challenge").Preload("Team").First(&solveDetail).Error; err != nil {
			zaphelper.Logger.Error("Announce first blood error", zap.Error(err))
		}

		var noticeCate models.NoticeCategory

		// 现在由算分逻辑计算三血分数，不使用 score-adjustment

		if newSolve.Rank == 1 {
			noticeCate = models.NoticeFirstBlood
		} else if newSolve.Rank == 2 {
			noticeCate = models.NoticeSecondBlood
		} else {
			noticeCate = models.NoticeThirdBlood
		}

		go func() {
			noticetool.InsertNotice(judge.GameID, noticeCate, []string{solveDetail.Team.TeamName, solveDetail.Challenge.Name})
		}()
	}

	judge.JudgeStatus = models.JudgeAC
	return nil
}

func FlagJudgeJob() {
	var judges []models.Judge
	if err := dbtool.DB().Where(
		"judge_status IN (?)",
		[]interface{}{models.JudgeQueueing, models.JudgeRunning},
	).Preload("TeamFlag").Preload("GameChallenge").Preload("Challenge").Preload("Team").Preload("Game").Find(&judges).Error; err != nil {
		fmt.Printf("database error: %v\n", err)
		return
	}

	for _, judge := range judges {
		if err := processQueueingJudge(&judge); err != nil {
			zaphelper.Logger.Error("Judge task failed", zap.Error(err), zap.Any("judge", judge))
		}

		if err := dbtool.DB().Save(&judge).Error; err != nil {
			fmt.Printf("database error: %v\n", err)
			continue
		}
	}
}
