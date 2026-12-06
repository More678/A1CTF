package models

import "testing"

// 隐藏或未审核通过的队伍不计入解出人数、排名、分值衰减和一二三血
func TestTeamCounted(t *testing.T) {
	cases := []struct {
		team Team
		want bool
	}{
		{Team{TeamStatus: ParticipateApproved}, true},
		{Team{TeamStatus: ParticipateApproved, Hidden: true}, false},
		{Team{TeamStatus: ParticipateBanned}, false},
		{Team{TeamStatus: ParticipatePending}, false},
	}
	for _, c := range cases {
		if got := c.team.Counted(); got != c.want {
			t.Errorf("%+v: Counted() = %v", c.team, got)
		}
	}
}
