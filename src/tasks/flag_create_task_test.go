package tasks

import (
	"strings"
	"testing"

	"a1ctf/src/db/models"
)

// NoLeet 关闭时（包括旧版本入队、没有这个字段的任务）动态 Flag 照常 leet；打开后原样生成
func TestGenerateUniqueFlagLeet(t *testing.T) {
	p := &CreateTeamFlagPayload{TeamHash: "abc", FlagType: models.FlagTypeDynamic, NoLeet: true}
	flag, err := generateUniqueFlag(p, "flag{hello_world_[team_hash]}", map[string]struct{}{})
	if err != nil || flag != "flag{hello_world_abc}" {
		t.Fatalf("no leet: %q %v", flag, err)
	}
	p.NoLeet = false
	changed := false
	for i := 0; i < 20 && !changed; i++ {
		flag, err = generateUniqueFlag(p, "flag{hello_world_[team_hash]}", map[string]struct{}{})
		if err != nil || !strings.HasSuffix(flag, "_abc}") {
			t.Fatalf("leet: %q %v", flag, err)
		}
		changed = flag != "flag{hello_world_abc}"
	}
	if !changed {
		t.Fatal("leet never changed the flag")
	}
}
