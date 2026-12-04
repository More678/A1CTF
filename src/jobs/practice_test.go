package jobs

import (
	"testing"
	"time"

	"a1ctf/src/db/models"
)

func TestIsPracticeJudge(t *testing.T) {
	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	stages := models.GameStages{
		{StageName: "Round 1", StartTime: start, EndTime: start.Add(2 * time.Hour)},
		{StageName: "Round 2", StartTime: start.Add(2 * time.Hour), EndTime: start.Add(4 * time.Hour)},
	}
	game := models.Game{StartTime: start, EndTime: start.Add(4 * time.Hour), Stages: &stages}
	round1, round2, unknown := "Round 1", "Round 2", "Round 9"

	cases := []struct {
		name  string
		stage *string
		at    time.Time
		want  bool
	}{
		{"stage running", &round1, start.Add(time.Hour), false},
		{"stage ended, game running", &round1, start.Add(3 * time.Hour), true},
		{"exactly at stage end", &round1, start.Add(2 * time.Hour), true},
		{"other stage running", &round2, start.Add(3 * time.Hour), false},
		{"no stage", nil, start.Add(3 * time.Hour), false},
		{"unknown stage", &unknown, start.Add(3 * time.Hour), false},
		{"after game end", &round1, start.Add(5 * time.Hour), false},
	}
	for _, c := range cases {
		judge := &models.Judge{
			JudgeTime:     c.at,
			Game:          game,
			GameChallenge: models.GameChallenge{BelongStage: c.stage},
		}
		if got := isPracticeJudge(judge); got != c.want {
			t.Errorf("%s: isPracticeJudge = %v, want %v", c.name, got, c.want)
		}
	}
}
