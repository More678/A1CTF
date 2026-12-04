// Package partscoring 计算分段得分题目的分数：各分段当前分数、动态衰减和一二三血加分。
package partscoring

import (
	"math"

	"a1ctf/src/db/models"
	dbtool "a1ctf/src/utils/db_tool"
)

// DynamicScore 动态分数公式：没有人解出时为满分，之后按解出人数指数衰减到最低分
func DynamicScore(total, minimal, difficulty float64, solveCount int32) float64 {
	if solveCount <= 0 || total <= 0 {
		return total
	}
	if difficulty <= 0 {
		difficulty = 1
	}
	minRatio := minimal / total
	dynamicRatio := (1 - minRatio) * math.Exp((1-float64(solveCount))/difficulty)
	return math.Floor(total * (minRatio + dynamicRatio))
}

// BloodRewardPercent 返回第 rank 名对应的血分百分比，没有血分时返回 0
func BloodRewardPercent(game *models.Game, rank int32) int64 {
	switch rank {
	case 1:
		return game.FirstBloodReward
	case 2:
		return game.SecondBloodReward
	case 3:
		return game.ThirdBloodReward
	}
	return 0
}

// BloodReward 按 base 分数计算第 rank 名的血分，没有血分时返回 0
func BloodReward(game *models.Game, base float64, rank int32) float64 {
	percent := BloodRewardPercent(game, rank)
	if percent <= 0 {
		return 0
	}
	return math.Max(math.Floor(base*float64(percent)/100.0), 1)
}

// ComputePartScores 计算分段题目各段当前分数。
// curScore 为按完整解出人数计算出的整题分数；partSolveCounts 为各段的解出队伍数（part_id -> count）。
// 返回各段分数，以及分段题目的整题分数（各段分数之和）。
func ComputePartScores(gc *models.GameChallenge, curScore float64, partSolveCounts map[string]int32) (map[string]float64, float64) {
	cfg := gc.JudgeConfig
	scores := make(map[string]float64, len(cfg.Parts))
	total := 0.0
	for _, part := range cfg.Parts {
		score := partScore(gc, part, curScore, partSolveCounts[part.ID])
		scores[part.ID] = score
		total += score
	}
	return scores, total
}

func partScore(gc *models.GameChallenge, part models.JudgePart, curScore float64, solveCount int32) float64 {
	if gc.JudgeConfig.DecayMode == models.PartModePart {
		return DynamicScore(gc.TotalScore*part.Ratio, gc.MinimalScore*part.Ratio, gc.Difficulty, solveCount)
	}
	return math.Floor(curScore * part.Ratio)
}

// WholeBloodEnabled 分段题目是否按「最先交全」发血分（普通题目也返回 true）
func WholeBloodEnabled(gc *models.GameChallenge) bool {
	return !gc.JudgeConfig.IsPartial() || gc.JudgeConfig.BloodMode != models.PartModePart
}

// SolveBaseScore 一条完整解出记录本身带来的分数：普通题目为整题分数，分段题目的分数来自各段，这里为 0
func SolveBaseScore(gc *models.GameChallenge) float64 {
	if gc.JudgeConfig.IsPartial() {
		return 0
	}
	return gc.CurScore
}

// PartScore 分段题目某一段的当前分数，按当前的分值设置和解题数现算，不读缓存，修改分值后立即生效。
// 整题衰减时按整题当前分数（cur_score）乘比例；按段衰减时按该段的解出队伍数计算。
// partSolveCounts 为该题各段的解出队伍数（part_id -> count），见 CountPartSolves。
func PartScore(gc *models.GameChallenge, partID string, partSolveCounts map[string]int32) float64 {
	part := gc.JudgeConfig.FindPart(partID)
	if part == nil {
		return 0
	}
	return partScore(gc, *part, gc.CurScore, partSolveCounts[partID])
}

// CountPartSolves 统计各题各段的解出队伍数：ingame_id -> part_id -> count
func CountPartSolves(partSolves []models.PartSolve) map[int64]map[string]int32 {
	counts := make(map[int64]map[string]int32)
	for _, ps := range partSolves {
		if counts[ps.IngameID] == nil {
			counts[ps.IngameID] = make(map[string]int32)
		}
		counts[ps.IngameID][ps.PartID]++
	}
	return counts
}

// LoadValidPartSolves 读取比赛时间内、正常参赛队伍的分段解题记录（预加载 GameChallenge、Team、Solver），按解题时间升序
func LoadValidPartSolves(gameIDs []int64) ([]models.PartSolve, error) {
	if len(gameIDs) == 0 {
		return nil, nil
	}
	var partSolves []models.PartSolve
	if err := dbtool.DB().Select("part_solves.*").
		Joins("JOIN games ON games.game_id = part_solves.game_id").
		Where("part_solves.game_id IN ? AND part_solves.solve_time >= games.start_time AND part_solves.solve_time <= games.end_time", gameIDs).
		Preload("GameChallenge").Preload("GameChallenge.Challenge").Preload("Team").Preload("Solver").
		Order("part_solves.solve_time ASC").
		Find(&partSolves).Error; err != nil {
		return nil, err
	}

	valid := make([]models.PartSolve, 0, len(partSolves))
	for _, ps := range partSolves {
		if ps.Team.TeamStatus == models.ParticipateApproved {
			valid = append(valid, ps)
		}
	}
	return valid, nil
}
