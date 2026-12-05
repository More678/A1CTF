package challengepack

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"path"
	"sort"
	"time"

	"github.com/lib/pq"
	"gopkg.in/yaml.v3"

	"a1ctf/src/db/models"
	k8stool "a1ctf/src/utils/k8s_tool"
)

func strPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func judgeConfig(j JudgeYAML, script string) *models.JudgeConfig {
	jt, _ := lookup(judgeTypes, j.Type)
	cfg := &models.JudgeConfig{JudgeType: jt, FlagTemplate: strPtr(j.FlagTemplate)}
	if j.Leet != nil && !*j.Leet {
		cfg.Leet = j.Leet
	}
	if jt == models.JudgeTypeScript {
		cfg.JudgeScript = &script
	}
	return cfg
}

// ToChallenge 把题目目录转换为题库题目，fileID 把目录内的相对路径换成导入后的 file_id
func ToChallenge(ch *Challenge, fileID func(rel string) string) models.Challenge {
	cfg := ch.Config
	category, _ := parseCategory(cfg.Category)
	flagType, _ := lookup(flagTypes, cfg.FlagType)
	out := models.Challenge{
		Name:        cfg.Name,
		Slug:        ch.Slug,
		Description: ch.Description,
		Category:    category,
		FlagType:    flagType,
		JudgeConfig: judgeConfig(cfg.Judge, ch.Script),
		AllowWAN:    cfg.AllowWAN,
		AllowDNS:    cfg.AllowDNS,
		Attachments: models.AttachmentConfigs{},
	}
	containers := k8stool.A1Containers{}
	for _, c := range cfg.Containers {
		ports := make([]k8stool.PortName, 0, len(c.Ports))
		for _, p := range c.Ports {
			ports = append(ports, k8stool.PortName{Name: p.Name, Port: p.Port})
		}
		command := c.Command
		if command == nil {
			command = []string{}
		}
		containers = append(containers, k8stool.A1Container{
			Name: c.Name, Image: c.Image, Command: command, Env: c.Env.toK8s(), ExposePorts: ports,
			CPULimit: c.CPULimit, MemoryLimit: c.MemoryLimit, StorageLimit: c.StorageLimit, Privileged: c.Privileged,
		})
	}
	out.ContainerConfig = &containers
	for _, a := range cfg.Attachments {
		at, _ := lookup(attachmentTypes, a.Type)
		item := models.AttachmentConfig{AttachName: a.Name, AttachType: at}
		switch at {
		case models.AttachmentTypeStaticFile:
			id := fileID(a.File)
			item.AttachHash = &id
		case models.AttachmentTypeRemoteFile:
			item.AttachURL = strPtr(a.URL)
		case models.AttachmentTypeDynamicFile:
			item.GenerateScript = strPtr(a.GenerateScript)
		case models.AttachmentTypeAttachmentPool:
			item.Pool = make([]models.AttachmentPoolEntry, 0, len(ch.Pool))
			for _, e := range ch.Pool {
				item.Pool = append(item.Pool, models.AttachmentPoolEntry{FileID: fileID(PoolFilesDir + "/" + e.File), Flag: e.Flag, FileName: e.File})
			}
		}
		out.Attachments = append(out.Attachments, item)
	}
	return out
}

// Fingerprint 题目内容的摘要：配置、描述、脚本和文件内容都相同时摘要相同，与文件名无关。
// hash 返回目录内相对路径对应文件内容的哈希
func Fingerprint(ch *Challenge, hash func(rel string) string) string {
	cfg := ch.Config
	cfg.Attachments = append([]AttachmentYAML(nil), cfg.Attachments...)
	for i := range cfg.Attachments {
		if cfg.Attachments[i].File != "" {
			cfg.Attachments[i].File = hash(cfg.Attachments[i].File)
		}
	}
	pool := make([]PoolEntryYAML, 0, len(ch.Pool))
	for _, e := range ch.Pool {
		pool = append(pool, PoolEntryYAML{Flag: e.Flag, File: hash(PoolFilesDir + "/" + e.File)})
	}
	b, _ := yaml.Marshal(struct {
		Config      ChallengeYAML
		Description string
		Script      string
		Pool        []PoolEntryYAML
	}{cfg, ch.Description, ch.Script, pool})
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// ToGame 把比赛目录转换为比赛设置、分组和公告；比赛默认隐藏。
// 需要邀请码时 InviteCode 为非空占位值，由调用方重新生成
func ToGame(g *Game, fileID func(rel string) string) (models.Game, []models.GameGroup, []models.Notice) {
	cfg := g.Config
	policy, _ := lookup(teamPolicies, cfg.TeamPolicy)
	stages := models.GameStages{}
	for _, s := range cfg.Stages {
		stages = append(stages, models.GameStage{StageName: s.Name, StartTime: s.StartTime, EndTime: s.EndTime})
	}
	asset := func(v string) *string {
		if v == "" {
			return nil
		}
		if _, ok := g.Files[v]; ok {
			u := FileDownloadPrefix + fileID(v)
			return &u
		}
		return &v
	}
	game := models.Game{
		Name:                   cfg.Name,
		Summary:                strPtr(cfg.Summary),
		Description:            strPtr(g.Description),
		Poster:                 asset(cfg.Poster),
		StartTime:              cfg.StartTime,
		EndTime:                cfg.EndTime,
		PracticeMode:           cfg.PracticeMode,
		TeamNumberLimit:        cfg.TeamNumberLimit,
		ContainerNumberLimit:   cfg.ContainerNumberLimit,
		RequireWp:              cfg.RequireWp,
		WpExpireTime:           cfg.WpExpireTime,
		WpStartTime:            cfg.WpStartTime,
		WpFormats:              pq.StringArray(cfg.WpFormats),
		WpMaxSize:              cfg.WpMaxSize,
		Stages:                 &stages,
		Visible:                false,
		ScoreboardEnabled:      cfg.ScoreboardEnabled,
		GameIconLight:          asset(cfg.IconLight),
		GameIconDark:           asset(cfg.IconDark),
		TeamPolicy:             policy,
		GroupInviteCodeEnabled: cfg.GroupInviteCode,
		FirstBloodReward:       cfg.FirstBloodReward,
		SecondBloodReward:      cfg.SecondBloodReward,
		ThirdBloodReward:       cfg.ThirdBloodReward,
	}
	if cfg.RequireInviteCode {
		placeholder := "import"
		game.InviteCode = &placeholder
	}
	if game.WpMaxSize == 0 {
		game.WpMaxSize = 50
	}
	if game.WpFormats == nil {
		game.WpFormats = pq.StringArray{}
	}
	groups := make([]models.GameGroup, 0, len(cfg.Groups))
	for i, gr := range cfg.Groups {
		groups = append(groups, models.GameGroup{GroupName: gr.Name, Description: strPtr(gr.Description), DisplayOrder: int32(i)})
	}
	now := time.Now().UTC()
	notices := make([]models.Notice, 0, len(g.Notices))
	for _, n := range g.Notices {
		t := n.Time
		if t.IsZero() {
			t = now
		}
		notices = append(notices, models.Notice{
			Announced:      true,
			CreateTime:     t,
			NoticeCategory: models.NoticeNewAnnounce,
			Data:           pq.StringArray{n.Title, n.Content},
		})
	}
	return game, groups, notices
}

// ToGameChallenge 比赛题目设置。没有评测覆盖项时 JudgeConfig 为 nil，由调用方使用题库的评测配置
func ToGameChallenge(item GameChallengeYAML, challengeID int64, script string) models.GameChallenge {
	hints := models.Hints{}
	now := time.Now().UTC()
	for _, h := range item.Hints {
		hints = append(hints, models.Hint{Content: h.Content, Visible: h.Visible, ReleaseTime: h.ReleaseTime, CreateTime: now})
	}
	gc := models.GameChallenge{
		ChallengeID:        challengeID,
		TotalScore:         item.Score,
		CurScore:           item.Score,
		MinimalScore:       item.MinimalScore,
		Difficulty:         item.Difficulty,
		Hints:              &hints,
		BelongStage:        strPtr(item.Stage),
		Visible:            item.Visible,
		BloodRewardEnabled: item.BloodReward,
	}
	if item.Judge != nil {
		gc.JudgeConfig = judgeConfig(*item.Judge, script)
	}
	return gc
}

// marshalYAML 两个空格缩进，多行文本输出为块文本
func marshalYAML(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Write 把包写入 zip，文件按路径排序。open 按 file_id 打开上传文件，打不开的文件跳过（导入时会报缺失）
func Write(zw *zip.Writer, p *Pack, open func(fileID string) (io.ReadCloser, error)) error {
	texts := map[string][]byte{}
	files := map[string]string{}
	addYAML := func(name string, v any) error {
		b, err := marshalYAML(v)
		if err != nil {
			return err
		}
		texts[name] = b
		return nil
	}
	addText := func(name, text string) {
		if text != "" {
			texts[name] = []byte(text)
		}
	}
	for _, ch := range p.Challenges {
		dir := ch.Dir()
		if err := addYAML(dir+"/"+ChallengeConfigName, ch.Config); err != nil {
			return err
		}
		addText(dir+"/"+DescriptionName, ch.Description)
		addText(dir+"/"+JudgeScriptName, ch.Script)
		if len(ch.Pool) > 0 {
			if err := addYAML(dir+"/"+PoolConfigName, ch.Pool); err != nil {
				return err
			}
		}
		for rel, id := range ch.Files {
			files[dir+"/"+rel] = id
		}
	}
	if g := p.Game; g != nil {
		if err := addYAML(GameConfigName, g.Config); err != nil {
			return err
		}
		addText(GameDescriptionName, g.Description)
		if len(g.Challenges) > 0 {
			if err := addYAML(GameChallengesName, g.Challenges); err != nil {
				return err
			}
		}
		if len(g.Notices) > 0 {
			if err := addYAML(GameNoticesName, g.Notices); err != nil {
				return err
			}
		}
		for s, script := range g.Scripts {
			addText(GameJudgeDir+"/"+s+".js", script)
		}
		for rel, id := range g.Files {
			files[path.Join(GameDir, rel)] = id
		}
	}

	names := make([]string, 0, len(texts)+len(files))
	for n := range texts {
		names = append(names, n)
	}
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, name := range names {
		if b, ok := texts[name]; ok {
			w, err := zw.Create(name)
			if err != nil {
				return err
			}
			if _, err := w.Write(b); err != nil {
				return err
			}
			continue
		}
		rc, err := open(files[name])
		if err != nil {
			continue
		}
		w, err := zw.Create(name)
		if err == nil {
			_, err = io.Copy(w, rc)
		}
		rc.Close()
		if err != nil {
			return err
		}
	}
	return nil
}
