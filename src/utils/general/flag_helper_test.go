package general

import (
	"strings"
	"testing"
)

func TestTemplateVariables(t *testing.T) {
	cases := []struct {
		template     string
		team, anyVar bool
	}{
		{"flag{[team_hash]}", true, true},
		{"flag{[team_name]_x}", true, true},
		{"flag{[uuid]}", true, true},
		{"flag{[random_string_8]}", true, true},
		{"flag{[game_id]}", false, true},
		{"flag{hello}", false, false},
		{"flag{[random_string_]}", false, false},
	}
	for _, c := range cases {
		if got := HasTeamVariable(c.template); got != c.team {
			t.Errorf("HasTeamVariable(%q) = %v", c.template, got)
		}
		if got := HasTemplateVariable(c.template); got != c.anyVar {
			t.Errorf("HasTemplateVariable(%q) = %v", c.template, got)
		}
	}
}

// 关闭 leet 时 flag 内容原样保留，只替换模板变量
func TestProcessFlagWithoutLeet(t *testing.T) {
	data := map[string]string{"team_hash": "abc"}
	if got := ProcessFlag("flag{hello_[team_hash]}", data, false); got != "flag{hello_abc}" {
		t.Fatalf("got %q", got)
	}
	got := ProcessFlag("flag{[uuid]}", data, false)
	if !strings.HasPrefix(got, "flag{") || len(got) != len("flag{}")+36 {
		t.Fatalf("got %q", got)
	}
}
