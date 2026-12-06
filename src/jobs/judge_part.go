package jobs

import (
	"a1ctf/src/db/models"
	dbtool "a1ctf/src/utils/db_tool"
	a1locks "a1ctf/src/utils/locks"
	noticetool "a1ctf/src/utils/notice_tool"
	"fmt"
	"time"

	"github.com/bytedance/sonic"
	"github.com/google/uuid"
)

// acceptPartJudge 分段得分题目判对某一段后的流程：
// 写入分段解题记录（同一段重复提交不得分），按 BLOOD 模式发分段一二三血公告，交全所有分段后写入完整解出记录。
func acceptPartJudge(judge *models.Judge, partID string) error {
	cfg := judge.GameChallenge.JudgeConfig
	part := cfg.FindPart(partID)
	if !cfg.IsPartial() || part == nil {
		judge.JudgeStatus = models.JudgeError
		return fmt.Errorf("judge script returned part %q which is not configured for game %d challenge %d", partID, judge.GameID, judge.ChallengeID)
	}

	result := models.JudgePartResult{
		PartID:     part.ID,
		PartName:   part.Name,
		TotalParts: len(cfg.Parts),
	}

	// 管理员队伍不写入任何解题记录
	if judge.Team.TeamType == models.TeamTypeAdmin {
		return finishPartJudge(judge, result)
	}

	a1locks.RankRWLock.Lock()
	defer a1locks.RankRWLock.Unlock()

	db := dbtool.DB()

	var existing int64
	if err := db.Model(&models.PartSolve{}).
		Where("ingame_id = ? AND team_id = ? AND part_id = ?", judge.IngameID, judge.TeamID, part.ID).
		Count(&existing).Error; err != nil {
		judge.JudgeStatus = models.JudgeError
		return fmt.Errorf("database error: %w", err)
	}

	if existing > 0 {
		result.Duplicate = true
	} else {
		// 计算这一段的排名（只算比赛时间内、正常参赛队伍的记录）
		var partSolves []models.PartSolve
		if err := db.Where("ingame_id = ? AND part_id = ? AND solve_time >= ? AND solve_time <= ?",
			judge.IngameID, part.ID, judge.Game.StartTime, judge.Game.EndTime).
			Preload("Team").Find(&partSolves).Error; err != nil {
			judge.JudgeStatus = models.JudgeError
			return fmt.Errorf("database error: %w", err)
		}
		rank := int32(1)
		for _, ps := range partSolves {
			if ps.Team.Counted() {
				rank++
			}
		}

		newPartSolve := models.PartSolve{
			PartSolveID: uuid.NewString(),
			JudgeID:     judge.JudgeID,
			IngameID:    judge.IngameID,
			GameID:      judge.GameID,
			ChallengeID: judge.ChallengeID,
			TeamID:      judge.TeamID,
			PartID:      part.ID,
			SolverID:    judge.SubmiterID,
			SolveTime:   time.Now().UTC(),
			Rank:        rank,
		}
		if err := db.Create(&newPartSolve).Error; err != nil {
			judge.JudgeStatus = models.JudgeError
			return fmt.Errorf("database error: %w", err)
		}

		// 隐藏队伍不发一二三血公告
		if cfg.BloodMode == models.PartModePart && rank <= 3 && !judge.Team.Hidden {
			announcePartBlood(judge, part, rank)
		}
	}

	// 统计本队已解出的分段
	var solvedPartIDs []string
	if err := db.Model(&models.PartSolve{}).
		Where("ingame_id = ? AND team_id = ?", judge.IngameID, judge.TeamID).
		Pluck("part_id", &solvedPartIDs).Error; err != nil {
		judge.JudgeStatus = models.JudgeError
		return fmt.Errorf("database error: %w", err)
	}
	solvedSet := make(map[string]bool)
	for _, id := range solvedPartIDs {
		solvedSet[id] = true
	}
	for _, p := range cfg.Parts {
		if solvedSet[p.ID] {
			result.SolvedParts++
		}
	}

	// 交全所有分段：写入完整解出记录（之前没写过的话）
	if !result.Duplicate && result.SolvedParts == result.TotalParts {
		var solved int64
		if err := db.Model(&models.Solve{}).
			Where("ingame_id = ? AND team_id = ? AND solve_status = ?", judge.IngameID, judge.TeamID, models.SolveCorrect).
			Count(&solved).Error; err != nil {
			judge.JudgeStatus = models.JudgeError
			return fmt.Errorf("database error: %w", err)
		}
		if solved == 0 {
			if err := insertSolve(judge, cfg.BloodMode != models.PartModePart); err != nil {
				return err
			}
		}
	}

	return finishPartJudge(judge, result)
}

func finishPartJudge(judge *models.Judge, result models.JudgePartResult) error {
	if result.SolvedParts == 0 {
		// 管理员队伍不记录进度，按本次命中的一段显示
		result.SolvedParts = 1
	}
	data, err := sonic.MarshalString(result)
	if err != nil {
		judge.JudgeStatus = models.JudgeError
		return err
	}
	judge.JudgeResult = data
	judge.JudgeStatus = models.JudgeAC
	return nil
}

func announcePartBlood(judge *models.Judge, part *models.JudgePart, rank int32) {
	var noticeCate models.NoticeCategory
	switch rank {
	case 1:
		noticeCate = models.NoticeFirstBlood
	case 2:
		noticeCate = models.NoticeSecondBlood
	default:
		noticeCate = models.NoticeThirdBlood
	}
	teamName := judge.Team.TeamName
	challengeName := fmt.Sprintf("%s (%s)", judge.Challenge.Name, part.Name)
	go func() {
		noticetool.InsertNotice(judge.GameID, noticeCate, []string{teamName, challengeName})
	}()
}
