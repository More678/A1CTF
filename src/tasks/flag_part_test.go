package tasks

import (
	"testing"

	"a1ctf/src/db/models"
)

// 只补缺少的分段 flag，有新增时返回 true
func TestFillPartFlags(t *testing.T) {
	p := &CreateTeamFlagPayload{TeamHash: "abc", FlagType: models.FlagTypeDynamic, NoLeet: true,
		PartTemplates: map[string]string{"p1": "flag{one_[team_hash]}", "p2": "flag{two_[team_hash]}"}}
	flags := models.PartFlags{"p1": "flag{kept}"}
	changed, err := fillPartFlags(p, &flags, map[string]struct{}{})
	if err != nil || !changed || flags["p1"] != "flag{kept}" || flags["p2"] != "flag{two_abc}" {
		t.Fatalf("changed=%v err=%v flags=%v", changed, err, flags)
	}
	changed, err = fillPartFlags(p, &flags, map[string]struct{}{})
	if err != nil || changed {
		t.Fatalf("second fill changed=%v err=%v", changed, err)
	}
}

// 同样的配置 ID 相同（防止重复入队）；模板、leet 或分段模板变化时 ID 不同（旧任务失败归档后，改好配置还能重新生成）
func TestTeamFlagTaskID(t *testing.T) {
	parts := map[string]string{"a": "flag{a}", "b": "flag{b}"}
	base := teamFlagTaskID("flag{x}", 1, 2, 3, true, parts)
	if base != teamFlagTaskID("flag{x}", 1, 2, 3, true, map[string]string{"b": "flag{b}", "a": "flag{a}"}) {
		t.Fatal("same config should give the same id")
	}
	for name, id := range map[string]string{
		"template": teamFlagTaskID("flag{y}", 1, 2, 3, true, parts),
		"leet":     teamFlagTaskID("flag{x}", 1, 2, 3, false, parts),
		"parts":    teamFlagTaskID("flag{x}", 1, 2, 3, true, map[string]string{"a": "flag{a}"}),
		"team":     teamFlagTaskID("flag{x}", 9, 2, 3, true, parts),
	} {
		if id == base {
			t.Errorf("%s change should change the id", name)
		}
	}
}
