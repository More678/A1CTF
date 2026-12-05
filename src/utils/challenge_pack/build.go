package challengepack

import (
	"fmt"
	"path"
	"strings"

	"github.com/google/uuid"

	"a1ctf/src/db/models"
)

// FileDownloadPrefix 比赛海报和图标引用上传文件的地址前缀
const FileDownloadPrefix = "/api/file/download/"

// DownloadURLFileID 从 /api/file/download/<id> 形式的地址中取出 file_id
func DownloadURLFileID(u *string) string {
	if u == nil || !strings.HasPrefix(*u, FileDownloadPrefix) {
		return ""
	}
	id := strings.TrimPrefix(*u, FileDownloadPrefix)
	if _, err := uuid.Parse(id); err != nil {
		return ""
	}
	return id
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func judgeYAML(cfg *models.JudgeConfig) (JudgeYAML, string) {
	if cfg == nil {
		return JudgeYAML{Type: judgeTypes[models.JudgeTypeDynamic]}, ""
	}
	j := JudgeYAML{Type: judgeTypes[cfg.JudgeType], FlagTemplate: deref(cfg.FlagTemplate)}
	if !cfg.LeetEnabled() {
		off := false
		j.Leet = &off
	}
	if cfg.JudgeType == models.JudgeTypeScript {
		return j, deref(cfg.JudgeScript)
	}
	return j, ""
}

// SameJudge 两份评测配置的类型、脚本和 flag 模板是否一致（分段信息由脚本决定，不比较）
func SameJudge(a, b *models.JudgeConfig) bool {
	ja, sa := judgeYAML(a)
	jb, sb := judgeYAML(b)
	return ja.Type == jb.Type && ja.FlagTemplate == jb.FlagTemplate && (ja.Leet == nil) == (jb.Leet == nil) && sa == sb
}

// BuildChallenge 把题库题目转换为题目目录，Files 的值为 file_id。uploads 用于取附件池条目缺省的文件名
func BuildChallenge(ch *models.Challenge) *Challenge {
	out := &Challenge{
		Slug:        ch.Slug,
		Category:    categoryName(ch.Category),
		Description: ch.Description,
		Files:       map[string]string{},
	}
	cfg := ChallengeYAML{
		Name:     ch.Name,
		Category: categoryName(ch.Category),
		FlagType: flagTypes[ch.FlagType],
		AllowWAN: ch.AllowWAN,
		AllowDNS: ch.AllowDNS,
	}
	cfg.Judge, out.Script = judgeYAML(ch.JudgeConfig)
	if ch.ContainerConfig != nil {
		for _, c := range *ch.ContainerConfig {
			ports := make([]PortYAML, 0, len(c.ExposePorts))
			for _, p := range c.ExposePorts {
				ports = append(ports, PortYAML{Name: p.Name, Port: p.Port})
			}
			if len(ports) == 0 {
				ports = nil
			}
			cfg.Containers = append(cfg.Containers, ContainerYAML{
				Name: c.Name, Image: c.Image, Command: c.Command, Env: envFromK8s(c.Env), Ports: ports,
				CPULimit: c.CPULimit, MemoryLimit: c.MemoryLimit, StorageLimit: c.StorageLimit, Privileged: c.Privileged,
			})
		}
	}

	attachments := newFileNamer(AttachmentsDir)
	for _, a := range ch.Attachments {
		item := AttachmentYAML{Name: a.AttachName, Type: attachmentTypes[a.AttachType]}
		switch a.AttachType {
		case models.AttachmentTypeStaticFile:
			if id := deref(a.AttachHash); id != "" {
				item.File = attachments.name(id, a.AttachName)
				out.Files[item.File] = id
			}
		case models.AttachmentTypeRemoteFile:
			item.URL = deref(a.AttachURL)
		case models.AttachmentTypeDynamicFile:
			item.GenerateScript = deref(a.GenerateScript)
		case models.AttachmentTypeAttachmentPool:
			pool := newFileNamer(PoolFilesDir)
			out.Pool = make([]PoolEntryYAML, 0, len(a.Pool))
			for i, e := range a.Pool {
				name := e.FileName
				if name == "" {
					name = fmt.Sprintf("%d.bin", i+1)
				}
				p := pool.name(e.FileID, name)
				out.Files[p] = e.FileID
				out.Pool = append(out.Pool, PoolEntryYAML{Flag: e.Flag, File: path.Base(p)})
			}
		}
		cfg.Attachments = append(cfg.Attachments, item)
	}
	out.Config = cfg
	return out
}

// BuildGame 把比赛转换为比赛目录。gameChallenges 需预加载 Challenge，Files 的值为 file_id，uploads 用于取海报和图标的扩展名
func BuildGame(game *models.Game, groups []models.GameGroup, gameChallenges []models.GameChallenge, notices []models.Notice, uploads map[string]models.Upload) *Game {
	out := &Game{Description: deref(game.Description), Scripts: map[string]string{}, Files: map[string]string{}}
	cfg := GameYAML{
		Name:                 game.Name,
		Summary:              deref(game.Summary),
		StartTime:            game.StartTime,
		EndTime:              game.EndTime,
		PracticeMode:         game.PracticeMode,
		TeamPolicy:           teamPolicies[game.TeamPolicy],
		TeamNumberLimit:      game.TeamNumberLimit,
		ContainerNumberLimit: game.ContainerNumberLimit,
		RequireInviteCode:    deref(game.InviteCode) != "",
		GroupInviteCode:      game.GroupInviteCodeEnabled,
		ScoreboardEnabled:    game.ScoreboardEnabled,
		FirstBloodReward:     game.FirstBloodReward,
		SecondBloodReward:    game.SecondBloodReward,
		ThirdBloodReward:     game.ThirdBloodReward,
		RequireWp:            game.RequireWp,
		WpStartTime:          game.WpStartTime,
		WpExpireTime:         game.WpExpireTime,
		WpFormats:            []string(game.WpFormats),
		WpMaxSize:            game.WpMaxSize,
	}
	if cfg.TeamPolicy == "" {
		cfg.TeamPolicy = teamPolicies[models.TeamPolicyAuto]
	}
	if len(cfg.WpFormats) == 0 {
		cfg.WpFormats = nil
	}
	if game.Stages != nil {
		for _, s := range *game.Stages {
			cfg.Stages = append(cfg.Stages, StageYAML{Name: s.StageName, StartTime: s.StartTime, EndTime: s.EndTime})
		}
	}
	asset := func(u *string, name string) string {
		id := DownloadURLFileID(u)
		if id == "" {
			return deref(u)
		}
		p := "assets/" + name + strings.ToLower(path.Ext(uploads[id].FileName))
		out.Files[p] = id
		return p
	}
	cfg.Poster = asset(game.Poster, "poster")
	cfg.IconLight = asset(game.GameIconLight, "icon-light")
	cfg.IconDark = asset(game.GameIconDark, "icon-dark")
	for _, g := range groups {
		cfg.Groups = append(cfg.Groups, GroupYAML{Name: g.GroupName, Description: deref(g.Description)})
	}
	out.Config = cfg

	for _, gc := range gameChallenges {
		item := GameChallengeYAML{
			Slug:         gc.Challenge.Slug,
			Score:        gc.TotalScore,
			MinimalScore: gc.MinimalScore,
			Difficulty:   gc.Difficulty,
			BloodReward:  gc.BloodRewardEnabled,
			Visible:      gc.Visible,
			Stage:        deref(gc.BelongStage),
		}
		if gc.Hints != nil {
			for _, h := range *gc.Hints {
				item.Hints = append(item.Hints, HintYAML{Content: h.Content, Visible: h.Visible, ReleaseTime: h.ReleaseTime})
			}
		}
		if gc.JudgeConfig != nil && !SameJudge(gc.JudgeConfig, gc.Challenge.JudgeConfig) {
			j, script := judgeYAML(gc.JudgeConfig)
			item.Judge = &j
			if script != "" {
				out.Scripts[item.Slug] = script
			}
		}
		out.Challenges = append(out.Challenges, item)
	}
	for _, n := range notices {
		item := NoticeYAML{Time: n.CreateTime}
		if len(n.Data) > 0 {
			item.Title = n.Data[0]
		}
		if len(n.Data) > 1 {
			item.Content = n.Data[1]
		}
		out.Notices = append(out.Notices, item)
	}
	return out
}
