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
