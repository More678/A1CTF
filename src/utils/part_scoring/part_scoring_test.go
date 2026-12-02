package partscoring

import (
	"testing"

	"a1ctf/src/db/models"
)

func partialChallenge(decay string) *models.GameChallenge {
	return &models.GameChallenge{
		TotalScore:   1000,
		MinimalScore: 100,
		Difficulty:   5,
		JudgeConfig: &models.JudgeConfig{
			JudgeType: models.JudgeTypeScript,
			Parts: []models.JudgePart{
				{ID: "a", Ratio: 0.3},
				{ID: "b", Ratio: 0.7},
			},
			DecayMode: decay,
		},
	}
}

func TestDynamicScore(t *testing.T) {
	if got := DynamicScore(1000, 100, 5, 0); got != 1000 {
		t.Fatalf("no solves: got %v", got)
	}
	if got := DynamicScore(1000, 100, 5, 1); got != 1000 {
		t.Fatalf("first solve keeps full score: got %v", got)
	}
	if got := DynamicScore(1000, 100, 5, 1000); got != 100 {
		t.Fatalf("many solves should reach minimal: got %v", got)
	}
}

func TestComputePartScoresWhole(t *testing.T) {
	gc := partialChallenge(models.PartModeWhole)
	scores, total := ComputePartScores(gc, 800, map[string]int32{"a": 10, "b": 1})
	if scores["a"] != 240 || scores["b"] != 560 || total != 800 {
		t.Fatalf("got %v total %v", scores, total)
	}
}

func TestComputePartScoresPerPart(t *testing.T) {
	gc := partialChallenge(models.PartModePart)
	scores, total := ComputePartScores(gc, 800, map[string]int32{"a": 0, "b": 1000})
	if scores["a"] != 300 || scores["b"] != 70 || total != 370 {
		t.Fatalf("got %v total %v", scores, total)
	}
}

func TestBloodReward(t *testing.T) {
	game := &models.Game{FirstBloodReward: 10, SecondBloodReward: 5, ThirdBloodReward: 0}
	if got := BloodReward(game, 300, 1); got != 30 {
		t.Fatalf("first blood: got %v", got)
	}
	if got := BloodReward(game, 10, 2); got != 1 {
		t.Fatalf("second blood should be at least 1: got %v", got)
	}
	if got := BloodReward(game, 300, 3); got != 0 {
		t.Fatalf("third blood disabled: got %v", got)
	}
	if got := BloodReward(game, 300, 4); got != 0 {
		t.Fatalf("rank 4: got %v", got)
	}
}

func TestSolveBaseAndBloodMode(t *testing.T) {
	gc := partialChallenge(models.PartModeWhole)
	gc.CurScore = 500
	if SolveBaseScore(gc) != 0 {
		t.Fatal("partial challenge solve should carry no base score")
	}
	if !WholeBloodEnabled(gc) {
		t.Fatal("default blood mode is whole")
	}
	gc.JudgeConfig.BloodMode = models.PartModePart
	if WholeBloodEnabled(gc) {
		t.Fatal("part blood mode disables whole blood")
	}
	plain := &models.GameChallenge{CurScore: 500, JudgeConfig: &models.JudgeConfig{JudgeType: models.JudgeTypeDynamic}}
	if SolveBaseScore(plain) != 500 || !WholeBloodEnabled(plain) {
		t.Fatal("plain challenge unchanged")
	}
}
