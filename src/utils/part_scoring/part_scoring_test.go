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

// 解出队伍越多，各段分数越低，且不低于各段最低分
func TestPartScoresDecayWithSolves(t *testing.T) {
	for _, mode := range []string{models.PartModeWhole, models.PartModePart} {
		gc := partialChallenge(mode)
		prev := map[string]float64{"a": 1e9, "b": 1e9}
		for n := int32(0); n <= 50; n++ {
			cur := DynamicScore(gc.TotalScore, gc.MinimalScore, gc.Difficulty, n)
			scores, total := ComputePartScores(gc, cur, map[string]int32{"a": n, "b": n})
			for _, p := range gc.JudgeConfig.Parts {
				s := scores[p.ID]
				if s > prev[p.ID] {
					t.Fatalf("%s n=%d part %s increased: %v -> %v", mode, n, p.ID, prev[p.ID], s)
				}
				if s < gc.MinimalScore*p.Ratio-1 {
					t.Fatalf("%s n=%d part %s below minimal: %v", mode, n, p.ID, s)
				}
				prev[p.ID] = s
			}
			if n == 5 && total >= gc.TotalScore {
				t.Fatalf("%s: no decay after 5 solves, total %v", mode, total)
			}
		}
		t.Logf("%s: after 50 solves a=%v b=%v", mode, prev["a"], prev["b"])
	}
}

// 修改分值后分段分数立即按新分值计算，不依赖缓存
func TestPartScoreFollowsScoreChange(t *testing.T) {
	gc := partialChallenge(models.PartModePart)
	counts := map[string]int32{"a": 0, "b": 0}
	if got := PartScore(gc, "a", counts); got != 300 {
		t.Fatalf("part a: got %v", got)
	}
	gc.TotalScore, gc.MinimalScore = 500, 50
	if got := PartScore(gc, "b", counts); got != 350 {
		t.Fatalf("part b after change: got %v", got)
	}

	whole := partialChallenge(models.PartModeWhole)
	whole.CurScore = 600
	if got := PartScore(whole, "b", nil); got != 420 {
		t.Fatalf("whole mode: got %v", got)
	}
	if got := PartScore(whole, "missing", nil); got != 0 {
		t.Fatalf("unknown part: got %v", got)
	}
}
