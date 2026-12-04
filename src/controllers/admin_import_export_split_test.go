package controllers

import (
	"archive/zip"
	"bytes"
	"testing"

	"a1ctf/src/db/models"

	"github.com/bytedance/sonic"
)

// TestSplitManifestRoundTrip 比赛导出时题目、比赛题目和公告各自成文件，导入时能完整读回
func TestSplitManifestRoundTrip(t *testing.T) {
	t.Chdir(t.TempDir())

	id1, id2 := int64(11), int64(7)
	m := &exportManifest{Format: exportFormat, Version: exportVersion, Type: exportTypeGame,
		Challenges: []models.Challenge{{ChallengeID: &id1, Name: "web"}, {ChallengeID: &id2, Name: "pwn"}},
		Game: &exportGame{
			Game:       models.Game{GameID: 1, Name: "g"},
			Groups:     []models.GameGroup{{GroupName: "grp"}},
			Challenges: []models.GameChallenge{{IngameID: 2, ChallengeID: 11, TotalScore: 500}, {IngameID: 5, ChallengeID: 7, TotalScore: 300}},
			Notices:    []models.Notice{{NoticeCategory: models.NoticeNewAnnounce, Data: []string{"hello"}}},
		},
		Files: map[string]exportFileInfo{},
	}
	entries := splitManifest(m)

	// manifest 中不再包含题目、比赛题目和公告
	raw, _ := sonic.Marshal(m)
	var plain map[string]any
	_ = sonic.Unmarshal(raw, &plain)
	if _, ok := plain["challenges"]; ok {
		t.Fatalf("manifest still has challenges: %s", raw)
	}
	game := plain["game"].(map[string]any)
	if _, ok := game["challenges"]; ok {
		t.Fatalf("manifest game still has challenges: %s", raw)
	}

	names := map[string]bool{}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create(exportManifestName)
	w.Write(raw)
	for _, e := range entries {
		names[e.name] = true
		b, _ := sonic.Marshal(e.data)
		w, _ := zw.Create(e.name)
		w.Write(b)
	}
	zw.Close()
	for _, n := range []string{"challenges/11.json", "challenges/7.json", "game/challenges/11.json", "game/challenges/7.json", "game/notices.json"} {
		if !names[n] {
			t.Fatalf("missing %s in %v", n, names)
		}
	}

	zr, _ := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	back, _, err := importArchive(zr, "user")
	if err != nil {
		t.Fatal(err)
	}
	if len(back.Challenges) != 2 || *back.Challenges[0].ChallengeID != 7 || back.Challenges[1].Name != "web" {
		t.Fatalf("challenges: %+v", back.Challenges)
	}
	if len(back.Game.Challenges) != 2 || back.Game.Challenges[0].IngameID != 2 || back.Game.Challenges[1].TotalScore != 300 {
		t.Fatalf("game challenges: %+v", back.Game.Challenges)
	}
	if len(back.Game.Notices) != 1 || back.Game.Notices[0].Data[0] != "hello" || len(back.Game.Groups) != 1 {
		t.Fatalf("notices/groups: %+v %+v", back.Game.Notices, back.Game.Groups)
	}
}

// TestImportVersion1 旧格式（题目都在 manifest.json 里）仍能导入
func TestImportVersion1(t *testing.T) {
	t.Chdir(t.TempDir())
	manifest := `{"format":"a1ctf-export","version":1,"type":"game","challenges":[{"challenge_id":3,"name":"a"}],` +
		`"game":{"game":{"name":"g"},"groups":[],"challenges":[{"challenge_id":3,"total_score":100}]},"files":{}}`
	back, _, err := importArchive(buildArchive(t, manifest, nil), "user")
	if err != nil {
		t.Fatal(err)
	}
	if len(back.Challenges) != 1 || len(back.Game.Challenges) != 1 || back.Game.Challenges[0].TotalScore != 100 {
		t.Fatalf("v1 import: %+v %+v", back.Challenges, back.Game)
	}
}
