package tasks

import (
	"regexp"
	"testing"

	k8stool "a1ctf/src/utils/k8s_tool"

	corev1 "k8s.io/api/core/v1"
)

func TestRenderContainerEnv(t *testing.T) {
	containers := k8stool.A1Containers{
		{Name: "web", Env: []corev1.EnvVar{
			{Name: "TEAM", Value: "[team_name]-[team_hash]"},
			{Name: "GAME", Value: "game_[game_id]"},
			{Name: "SECRET", Value: "[random_string_8]"},
			{Name: "PLAIN", Value: "hello"},
		}},
		{Name: "db"},
	}
	data := map[string]string{"team_hash": "abc123", "team_name": "Alpha", "game_id": "7"}

	got := renderContainerEnv(containers, data)

	want := map[string]string{"TEAM": "Alpha-abc123", "GAME": "game_7", "PLAIN": "hello"}
	for _, e := range got[0].Env {
		if w, ok := want[e.Name]; ok && e.Value != w {
			t.Errorf("%s = %q, want %q", e.Name, e.Value, w)
		}
		if e.Name == "SECRET" && !regexp.MustCompile(`^[A-Za-z0-9]{8}$`).MatchString(e.Value) {
			t.Errorf("SECRET = %q, want 8 random chars", e.Value)
		}
	}
	if containers[0].Env[0].Value != "[team_name]-[team_hash]" {
		t.Errorf("input config was modified: %q", containers[0].Env[0].Value)
	}
	if len(got[1].Env) != 0 {
		t.Errorf("container without env got %v", got[1].Env)
	}
}
