package challengepack

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	corev1 "k8s.io/api/core/v1"

	"a1ctf/src/db/models"
	k8stool "a1ctf/src/utils/k8s_tool"
)

func ptr[T any](v T) *T { return &v }

func sampleChallenge() models.Challenge {
	script := "const FLAG = 'flag{x}'\nfunction check(){}\n"
	return models.Challenge{
		ChallengeID: ptr(int64(7)),
		Name:        "SQL Injection",
		Slug:        "sql-injection",
		Description: "# Title\n\nline two\n",
		Category:    models.CategoryWEB,
		FlagType:    models.FlagTypeAttachmentPool,
		JudgeConfig: &models.JudgeConfig{JudgeType: models.JudgeTypeScript, JudgeScript: &script, FlagTemplate: ptr("flag{x}")},
		AllowWAN:    true,
		ContainerConfig: &k8stool.A1Containers{{
			Name: "web", Image: "nginx:latest", Command: []string{},
			Env:         []corev1.EnvVar{{Name: "B", Value: "2"}, {Name: "A", Value: "x=$(B)"}},
			ExposePorts: []k8stool.PortName{{Name: "http", Port: 80}},
			CPULimit:    500,
		}},
		Attachments: models.AttachmentConfigs{
			{AttachName: "src.zip", AttachType: models.AttachmentTypeStaticFile, AttachHash: ptr("file-1")},
			{AttachName: "src.zip", AttachType: models.AttachmentTypeStaticFile, AttachHash: ptr("file-2")},
			{AttachName: "mirror", AttachType: models.AttachmentTypeRemoteFile, AttachURL: ptr("https://example.com/a")},
			{AttachName: "pool", AttachType: models.AttachmentTypeAttachmentPool, Pool: []models.AttachmentPoolEntry{
				{FileID: "p1", Flag: "flag{1}", FileName: "a.bin"},
				{FileID: "p2", Flag: "flag{2}"},
			}},
		},
	}
}

var sampleFiles = map[string]string{"file-1": "one", "file-2": "two", "p1": "pool one", "p2": "pool two", "poster": "png"}

func sampleGame() (models.Game, []models.GameGroup, []models.GameChallenge, []models.Notice) {
	start := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	ch := sampleChallenge()
	other := "const FLAG = 'flag{y}'\n"
	game := models.Game{
		Name: "Final", Summary: ptr("sum"), Description: ptr("desc\nmore\n"), Poster: ptr(FileDownloadPrefix + "0b8f6a9e-3c39-4a3e-9d3c-111111111111"),
		InviteCode: ptr("secret"), StartTime: start, EndTime: start.Add(48 * time.Hour), TeamPolicy: models.TeamPolicyManual,
		TeamNumberLimit: 4, WpExpireTime: start.Add(72 * time.Hour), WpMaxSize: 50,
		Stages: &models.GameStages{{StageName: "day1", StartTime: start, EndTime: start.Add(24 * time.Hour)}},
		FirstBloodReward: 5,
	}
	groups := []models.GameGroup{{GroupName: "school", Description: ptr("students"), InviteCode: "uuid"}}
	gcs := []models.GameChallenge{
		{IngameID: 3, ChallengeID: 7, Challenge: ch, TotalScore: 500, MinimalScore: 100, Difficulty: 5, Visible: true, BelongStage: ptr("day1"),
			JudgeConfig: ch.JudgeConfig,
			Hints:       &models.Hints{{Content: "try harder\nreally", Visible: true, CreateTime: start}}},
		{IngameID: 4, ChallengeID: 7, Challenge: ch, TotalScore: 300,
			JudgeConfig: &models.JudgeConfig{JudgeType: models.JudgeTypeScript, JudgeScript: &other}},
	}
	gcs[1].Challenge.Slug = "other"
	notices := []models.Notice{{CreateTime: start, NoticeCategory: models.NoticeNewAnnounce, Data: []string{"Hello", "line1\nline2"}}}
	return game, groups, gcs, notices
}

// writeZip 用 Write 生成 zip，文件内容来自 sampleFiles；prefix 非空时整个包多套一层目录
func writeZip(t *testing.T, p *Pack, prefix string) *zip.Reader {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	err := Write(zw, p, func(id string) (io.ReadCloser, error) {
		if id == "0b8f6a9e-3c39-4a3e-9d3c-111111111111" {
			id = "poster"
		}
		data, ok := sampleFiles[id]
		if !ok {
			return nil, fs.ErrNotExist
		}
		return io.NopCloser(strings.NewReader(data)), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	zw.Close()
	if prefix != "" {
		zr, _ := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
		var wrapped bytes.Buffer
		ww := zip.NewWriter(&wrapped)
		for _, f := range zr.File {
			r, _ := f.Open()
			w, _ := ww.Create(prefix + "/" + f.Name)
			io.Copy(w, r)
			r.Close()
		}
		ww.Close()
		buf = wrapped
	}
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	return zr
}

func zipText(t *testing.T, zr *zip.Reader, name string) string {
	t.Helper()
	b, err := fs.ReadFile(zr, name)
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return string(b)
}

func hashOf(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// 读回的题目：文件 id 换成包内路径，哈希按内容计算
func readBack(t *testing.T, fsys fs.FS, ch *Challenge) (models.Challenge, string) {
	t.Helper()
	model := ToChallenge(ch, func(rel string) string { return ch.Files[rel] })
	fp := Fingerprint(ch, func(rel string) string {
		b, err := fs.ReadFile(fsys, ch.Files[rel])
		if err != nil {
			t.Fatal(err)
		}
		return hashOf(string(b))
	})
	return model, fp
}

func libraryFingerprint(ch *models.Challenge) string {
	lib := BuildChallenge(ch)
	return Fingerprint(lib, func(rel string) string { return hashOf(sampleFiles[lib.Files[rel]]) })
}

func TestChallengeRoundTrip(t *testing.T) {
	ch := sampleChallenge()
	zr := writeZip(t, &Pack{Challenges: []*Challenge{BuildChallenge(&ch)}}, "")

	names := []string{}
	for _, f := range zr.File {
		names = append(names, f.Name)
	}
	want := []string{
		"challenges/web/sql-injection/attachments/src-2.zip",
		"challenges/web/sql-injection/attachments/src.zip",
		"challenges/web/sql-injection/challenge.yaml",
		"challenges/web/sql-injection/description.md",
		"challenges/web/sql-injection/judge.js",
		"challenges/web/sql-injection/pool/files/2.bin",
		"challenges/web/sql-injection/pool/files/a.bin",
		"challenges/web/sql-injection/pool/pool.yaml",
	}
	if strings.Join(names, "\n") != strings.Join(want, "\n") {
		t.Fatalf("files:\n%s", strings.Join(names, "\n"))
	}
	cfg := zipText(t, zr, "challenges/web/sql-injection/challenge.yaml")
	for _, s := range []string{"category: web\n", "flag_type: pool\n", "  type: script\n", "      - B: \"2\"\n      - A: x=$(B)\n", "    file: attachments/src-2.zip\n"} {
		if !strings.Contains(cfg, s) {
			t.Fatalf("challenge.yaml missing %q:\n%s", s, cfg)
		}
	}
	if strings.Contains(cfg, "description") || strings.Contains(cfg, "challenge_id") || strings.Contains(cfg, "create_time") {
		t.Fatalf("challenge.yaml has runtime fields:\n%s", cfg)
	}

	fsys, err := Root(zr)
	if err != nil {
		t.Fatal(err)
	}
	p, err := Read(fsys)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Challenges) != 1 || p.Game != nil {
		t.Fatalf("pack: %+v", p)
	}
	back, fp := readBack(t, fsys, p.Challenges[0])
	if back.Name != ch.Name || back.Slug != ch.Slug || back.Description != ch.Description || back.Category != ch.Category ||
		back.FlagType != ch.FlagType || *back.JudgeConfig.JudgeScript != *ch.JudgeConfig.JudgeScript || !back.AllowWAN || back.AllowDNS {
		t.Fatalf("challenge: %+v", back)
	}
	c := (*back.ContainerConfig)[0]
	if c.Env[0].Name != "B" || c.Env[1].Value != "x=$(B)" || c.ExposePorts[0].Port != 80 || c.CPULimit != 500 {
		t.Fatalf("container: %+v", c)
	}
	a := back.Attachments
	if len(a) != 4 || *a[1].AttachHash != "challenges/web/sql-injection/attachments/src-2.zip" || *a[2].AttachURL != "https://example.com/a" ||
		len(a[3].Pool) != 2 || a[3].Pool[1].Flag != "flag{2}" || a[3].Pool[1].FileName != "2.bin" {
		t.Fatalf("attachments: %+v", a)
	}
	if fp != libraryFingerprint(&ch) {
		t.Fatal("fingerprint changed after round trip")
	}

	// 同样内容每次导出结果一致
	again := writeZip(t, &Pack{Challenges: []*Challenge{BuildChallenge(&ch)}}, "")
	if zipText(t, again, "challenges/web/sql-injection/challenge.yaml") != cfg {
		t.Fatal("export is not deterministic")
	}
}

// 内容相同（文件名不同也算）指纹一致；描述、配置或文件内容不同则不一致
func TestFingerprint(t *testing.T) {
	base := sampleChallenge()
	fp := libraryFingerprint(&base)

	renamed := sampleChallenge()
	renamed.Attachments[3].Pool[0].FileName = "other.bin"
	if libraryFingerprint(&renamed) != fp {
		t.Fatal("pool file name should not matter")
	}
	for name, mutate := range map[string]func(*models.Challenge){
		"description": func(c *models.Challenge) { c.Description += "x" },
		"script":      func(c *models.Challenge) { s := *c.JudgeConfig.JudgeScript + "//"; c.JudgeConfig.JudgeScript = &s },
		"flag":        func(c *models.Challenge) { c.Attachments[3].Pool[0].Flag = "flag{9}" },
		"file":        func(c *models.Challenge) { c.Attachments[0].AttachHash = ptr("file-2") },
		"env order":   func(c *models.Challenge) { e := (*c.ContainerConfig)[0].Env; e[0], e[1] = e[1], e[0] },
	} {
		c := sampleChallenge()
		mutate(&c)
		if libraryFingerprint(&c) == fp {
			t.Fatalf("%s change not detected", name)
		}
	}
}

func TestGameRoundTrip(t *testing.T) {
	game, groups, gcs, notices := sampleGame()
	uploads := map[string]models.Upload{"0b8f6a9e-3c39-4a3e-9d3c-111111111111": {FileName: "Poster.PNG"}}
	chs := []models.Challenge{gcs[0].Challenge, gcs[1].Challenge}
	p := &Pack{Challenges: []*Challenge{BuildChallenge(&chs[0]), BuildChallenge(&chs[1])}, Game: BuildGame(&game, groups, gcs, notices, uploads)}
	zr := writeZip(t, p, "my-ctf")

	gy := zipText(t, zr, "my-ctf/game/game.yaml")
	for _, s := range []string{"start_time: 2026-12-01T08:00:00Z\n", "team_policy: manual\n", "require_invite_code: true\n", "poster: assets/poster.png\n", "  - name: school\n"} {
		if !strings.Contains(gy, s) {
			t.Fatalf("game.yaml missing %q:\n%s", s, gy)
		}
	}
	if strings.Contains(gy, "secret") || strings.Contains(gy, "uuid") || strings.Contains(gy, "visible") {
		t.Fatalf("game.yaml leaks invite codes or visibility:\n%s", gy)
	}
	cy := zipText(t, zr, "my-ctf/game/challenges.yaml")
	if !strings.Contains(cy, "content: |-\n") || strings.Count(cy, "judge:") != 1 {
		t.Fatalf("challenges.yaml:\n%s", cy)
	}
	if zipText(t, zr, "my-ctf/game/judge/other.js") != "const FLAG = 'flag{y}'\n" {
		t.Fatal("judge override script missing")
	}
	if ny := zipText(t, zr, "my-ctf/game/notices.yaml"); !strings.Contains(ny, "content: |-\n    line1\n    line2\n") {
		t.Fatalf("notices.yaml:\n%s", ny)
	}

	fsys, err := Root(zr)
	if err != nil {
		t.Fatal(err)
	}
	back, err := Read(fsys)
	if err != nil {
		t.Fatal(err)
	}
	if len(back.Challenges) != 2 || back.Game == nil {
		t.Fatalf("pack: %+v", back)
	}
	g, gr, ns := ToGame(back.Game, func(rel string) string { return "new-" + rel })
	if g.Name != "Final" || g.Visible || *g.Poster != FileDownloadPrefix+"new-assets/poster.png" || *g.InviteCode == "secret" ||
		g.TeamPolicy != models.TeamPolicyManual || !g.StartTime.Equal(game.StartTime) || (*g.Stages)[0].StageName != "day1" || *g.Description != "desc\nmore\n" {
		t.Fatalf("game: %+v", g)
	}
	if len(gr) != 1 || gr[0].GroupName != "school" || *gr[0].Description != "students" || gr[0].InviteCode != "" {
		t.Fatalf("groups: %+v", gr)
	}
	if len(ns) != 1 || ns[0].Data[1] != "line1\nline2" || !ns[0].Announced || !ns[0].CreateTime.Equal(notices[0].CreateTime) {
		t.Fatalf("notices: %+v", ns)
	}
	items := back.Game.Challenges
	if len(items) != 2 || items[0].Slug != "sql-injection" || items[0].Judge != nil || items[1].Judge == nil {
		t.Fatalf("game challenges: %+v", items)
	}
	gc0 := ToGameChallenge(items[0], 1, back.Game.Scripts[items[0].Slug])
	gc1 := ToGameChallenge(items[1], 2, back.Game.Scripts[items[1].Slug])
	if gc0.TotalScore != 500 || gc0.CurScore != 500 || !gc0.Visible || *gc0.BelongStage != "day1" || (*gc0.Hints)[0].Content != "try harder\nreally" || gc0.JudgeConfig != nil {
		t.Fatalf("gc0: %+v", gc0)
	}
	if *gc1.JudgeConfig.JudgeScript != "const FLAG = 'flag{y}'\n" {
		t.Fatalf("gc1 judge: %+v", gc1.JudgeConfig)
	}
}

func readErr(t *testing.T, files fstest.MapFS) *Error {
	t.Helper()
	fsys, err := Root(files)
	if err == nil {
		_, err = Read(fsys)
	}
	var perr *Error
	if !errors.As(err, &perr) {
		t.Fatalf("expected pack error, got %v", err)
	}
	return perr
}

const minimalYAML = "name: a\ncategory: misc\nflag_type: static\njudge:\n  type: dynamic\n"

func TestReadErrors(t *testing.T) {
	cases := map[string]struct {
		files fstest.MapFS
		path  string
		msg   string
	}{
		"unknown field": {fstest.MapFS{"challenges/misc/a/challenge.yaml": {Data: []byte(minimalYAML + "flagtype: x\n")}},
			"challenges/misc/a/challenge.yaml", "line 6: field flagtype not found"},
		"bad slug": {fstest.MapFS{"challenges/misc/A_b/challenge.yaml": {Data: []byte(minimalYAML)}},
			"challenges/misc/A_b", "not a valid slug"},
		"missing file": {fstest.MapFS{"challenges/misc/a/challenge.yaml": {Data: []byte(minimalYAML + "attachments:\n  - name: x\n    type: static\n    file: attachments/x\n")}},
			"challenges/misc/a/attachments/x", "file is missing"},
		"escape dir": {fstest.MapFS{"challenges/misc/a/challenge.yaml": {Data: []byte(minimalYAML + "attachments:\n  - name: x\n    type: static\n    file: ../b/x\n")}},
			"challenges/misc/a/challenge.yaml", "attachments[0].file"},
		"script missing": {fstest.MapFS{"challenges/misc/a/challenge.yaml": {Data: []byte(strings.Replace(minimalYAML, "dynamic", "script", 1))}},
			"challenges/misc/a/judge.js", "file is missing"},
		"bad env": {fstest.MapFS{"challenges/misc/a/challenge.yaml": {Data: []byte(minimalYAML + "containers:\n  - name: c\n    image: i\n    env:\n      A: 1\n")}},
			"challenges/misc/a/challenge.yaml", "env must be a list"},
		"duplicate slug": {fstest.MapFS{
			"challenges/misc/a/challenge.yaml": {Data: []byte(minimalYAML)},
			"challenges/web/a/challenge.yaml":  {Data: []byte(minimalYAML)},
		}, "challenges/web/a", "also used by challenges/misc/a"},
		"unknown stage": {fstest.MapFS{
			"game/game.yaml":       {Data: []byte("name: g\nstart_time: 2026-01-01T00:00:00Z\nend_time: 2026-01-02T00:00:00Z\nteam_policy: auto\nwp_expire_time: 2026-01-03T00:00:00Z\n")},
			"game/challenges.yaml": {Data: []byte("- slug: a\n  score: 100\n  minimal_score: 10\n  difficulty: 5\n  stage: nope\n")},
		}, "game/challenges.yaml", `stage "nope" is not defined`},
		"no root": {fstest.MapFS{"x/y/z.txt": {Data: []byte("1")}}, ".", "no challenges/ or game/"},
	}
	for name, tc := range cases {
		err := readErr(t, tc.files)
		if err.Path != tc.path || !strings.Contains(err.Msg, tc.msg) {
			t.Errorf("%s: got %q", name, err.Error())
		}
		if strings.Contains(err.Msg, "challengepack.") {
			t.Errorf("%s: message leaks Go type: %q", name, err.Msg)
		}
	}
}

// 压缩 git 仓库目录时多出的一层文件夹，以及 macOS 附带的 __MACOSX 目录
func TestRootSkipsWrapperDir(t *testing.T) {
	fsys, err := Root(fstest.MapFS{
		"repo/challenges/misc/a/challenge.yaml": {Data: []byte(minimalYAML)},
		"__MACOSX/repo/._x":                     {Data: []byte("x")},
	})
	if err != nil {
		t.Fatal(err)
	}
	p, err := Read(fsys)
	if err != nil || len(p.Challenges) != 1 || p.Challenges[0].Slug != "a" {
		t.Fatalf("read: %+v %v", p, err)
	}
}

// 关闭 leet 时导出 leet: false，读回后仍然关闭；开启时不写这个字段
func TestLeetRoundTrip(t *testing.T) {
	ch := sampleChallenge()
	off := false
	ch.JudgeConfig = &models.JudgeConfig{JudgeType: models.JudgeTypeDynamic, FlagTemplate: ptr("flag{[uuid]}"), Leet: &off}
	zr := writeZip(t, &Pack{Challenges: []*Challenge{BuildChallenge(&ch)}}, "")
	cfg := zipText(t, zr, "challenges/web/sql-injection/challenge.yaml")
	if !strings.Contains(cfg, "  leet: false\n") {
		t.Fatalf("challenge.yaml:\n%s", cfg)
	}
	fsys, err := Root(zr)
	if err != nil {
		t.Fatal(err)
	}
	p, err := Read(fsys)
	if err != nil {
		t.Fatal(err)
	}
	back, _ := readBack(t, fsys, p.Challenges[0])
	if back.JudgeConfig.LeetEnabled() {
		t.Fatal("leet should stay off")
	}

	on := sampleChallenge()
	if strings.Contains(zipText(t, writeZip(t, &Pack{Challenges: []*Challenge{BuildChallenge(&on)}}, ""), "challenges/web/sql-injection/challenge.yaml"), "leet") {
		t.Fatal("leet on should be omitted")
	}
	if SameJudge(ch.JudgeConfig, &models.JudgeConfig{JudgeType: models.JudgeTypeDynamic, FlagTemplate: ptr("flag{[uuid]}")}) {
		t.Fatal("leet difference not detected")
	}
}
