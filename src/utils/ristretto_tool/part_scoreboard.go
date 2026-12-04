package ristretto_tool

import (
	"errors"
	"fmt"

	"a1ctf/src/db/models"
	partscoring "a1ctf/src/utils/part_scoring"
	"a1ctf/src/webmodels"
)

// applyPartSolves 把分段得分题目的各段分数、分段血分计入队伍分数：
// 已交全的题目把分数累加到对应的 SolvedChallenges 项，未交全的题目记入 PartialChallenges。
func applyPartSolves(game *models.Game, teamDataMap map[int64]webmodels.TeamScoreItem) error {
	partSolves, err := partscoring.LoadValidPartSolves([]int64{game.GameID})
	if err != nil {
		return errors.New("failed to load part solves")
	}

	type progress struct {
		challengeName string
		score         float64
		solvedParts   int
		totalParts    int
	}
	partCounts := partscoring.CountPartSolves(partSolves)
	// team_id -> challenge_id -> 进度
	progressMap := make(map[int64]map[int64]*progress)

	for _, ps := range partSolves {
		gc := ps.GameChallenge
		if !gc.Visible || !gc.JudgeConfig.IsPartial() {
			continue
		}
		teamData, exists := teamDataMap[ps.TeamID]
		if !exists {
			continue
		}
		part := gc.JudgeConfig.FindPart(ps.PartID)
		if part == nil {
			continue
		}

		partScore := partscoring.PartScore(&gc, ps.PartID, partCounts[ps.IngameID])
		earned := partScore

		if gc.BloodRewardEnabled && gc.JudgeConfig.BloodMode == models.PartModePart {
			if reward := partscoring.BloodReward(game, partScore, ps.Rank); reward > 0 {
				reason := "Third Blood Reward"
				switch ps.Rank {
				case 1:
					reason = "First Blood Reward"
				case 2:
					reason = "Second Blood Reward"
				}
				teamData.ScoreAdjustments = append(teamData.ScoreAdjustments, webmodels.TeamScoreAdjustmentItem{
					AdjustmentID:   -1,
					AdjustmentType: string(models.AdjustmentTypeReward),
					ScoreChange:    reward,
					Reason:         fmt.Sprintf("%s for %s (%s)", reason, gc.Challenge.Name, part.Name),
					CreatedAt:      ps.SolveTime,
				})
				earned += reward
			}
		}

		teamData.Score += earned
		if teamData.LastSolveTime < ps.SolveTime.UnixMilli() {
			teamData.LastSolveTime = ps.SolveTime.UnixMilli()
		}
		teamDataMap[ps.TeamID] = teamData

		if progressMap[ps.TeamID] == nil {
			progressMap[ps.TeamID] = make(map[int64]*progress)
		}
		p, ok := progressMap[ps.TeamID][ps.ChallengeID]
		if !ok {
			p = &progress{challengeName: gc.Challenge.Name, totalParts: len(gc.JudgeConfig.Parts)}
			progressMap[ps.TeamID][ps.ChallengeID] = p
		}
		p.score += earned
		p.solvedParts++
	}

	for teamID, challenges := range progressMap {
		teamData := teamDataMap[teamID]
		for challengeID, p := range challenges {
			completed := false
			for i := range teamData.SolvedChallenges {
				if teamData.SolvedChallenges[i].ChallengeID == challengeID {
					teamData.SolvedChallenges[i].Score += p.score
					completed = true
					break
				}
			}
			if !completed {
				teamData.PartialChallenges = append(teamData.PartialChallenges, webmodels.TeamPartialSolveItem{
					ChallengeID:   challengeID,
					ChallengeName: p.challengeName,
					Score:         p.score,
					SolvedParts:   p.solvedParts,
					TotalParts:    p.totalParts,
				})
			}
		}
		teamDataMap[teamID] = teamData
	}
	return nil
}

// partCount 分段得分题目的分段数，普通题目返回 0
func partCount(cfg *models.JudgeConfig) int {
	if !cfg.IsPartial() {
		return 0
	}
	return len(cfg.Parts)
}
