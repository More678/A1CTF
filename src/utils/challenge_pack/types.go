// Package challengepack 结构化的题目包：题库题目和比赛按目录和 YAML 文件组织，可以直接放进 git 维护。
//
//	challenges/<分类>/<标识>/
//	  challenge.yaml      题目配置
//	  description.md      题目描述
//	  judge.js            评测脚本（脚本评测时）
//	  attachments/        静态附件，按附件名存放
//	  pool/pool.yaml      附件池条目（flag 和对应文件）
//	  pool/files/         附件池文件，按原文件名存放
//	game/                 仅比赛包
//	  game.yaml           比赛设置和分组
//	  description.md      比赛介绍
//	  challenges.yaml     比赛题目设置，按比赛内顺序
//	  judge/<标识>.js     和题库不同的评测脚本
//	  notices.yaml        公告
//	  assets/             海报和图标
//
// 包里不含数据库 id、运行时数据和邀请码，同样的内容每次导出结果一致。
package challengepack

import (
	"fmt"
	"strings"
	"time"

	"a1ctf/src/db/models"
)

const (
	ChallengesDir       = "challenges"
	GameDir             = "game"
	ChallengeConfigName = "challenge.yaml"
	DescriptionName     = "description.md"
	JudgeScriptName     = "judge.js"
	AttachmentsDir      = "attachments"
	PoolConfigName      = "pool/pool.yaml"
	PoolFilesDir        = "pool/files"
	GameConfigName      = "game/game.yaml"
	GameDescriptionName = "game/description.md"
	GameChallengesName  = "game/challenges.yaml"
	GameNoticesName     = "game/notices.yaml"
	GameJudgeDir        = "game/judge"
	GameAssetsDir       = "game/assets"
)

// ChallengeYAML challenge.yaml
type ChallengeYAML struct {
	Name        string           `yaml:"name"`
	Category    string           `yaml:"category"`
	FlagType    string           `yaml:"flag_type"`
	Judge       JudgeYAML        `yaml:"judge"`
	AllowWAN    bool             `yaml:"allow_wan,omitempty"`
	AllowDNS    bool             `yaml:"allow_dns,omitempty"`
	Containers  []ContainerYAML  `yaml:"containers,omitempty"`
	Attachments []AttachmentYAML `yaml:"attachments,omitempty"`
}

// JudgeYAML 评测配置，脚本评测时脚本在单独的 .js 文件里
type JudgeYAML struct {
	Type         string `yaml:"type"`
	FlagTemplate string `yaml:"flag_template,omitempty"`
	// Leet 只有关闭时才写 false，不写为开启
	Leet *bool `yaml:"leet,omitempty"`
}

type ContainerYAML struct {
	Name         string     `yaml:"name"`
	Image        string     `yaml:"image"`
	Command      []string   `yaml:"command,omitempty"`
	Env          EnvList    `yaml:"env,omitempty"`
	Ports        []PortYAML `yaml:"ports,omitempty"`
	CPULimit     int64      `yaml:"cpu_limit,omitempty"`
	MemoryLimit  int64      `yaml:"memory_limit,omitempty"`
	StorageLimit int64      `yaml:"storage_limit,omitempty"`
	Privileged   bool       `yaml:"privileged,omitempty"`
}

type PortYAML struct {
	Name string `yaml:"name"`
	Port int32  `yaml:"port"`
}

// AttachmentYAML 附件。静态附件的 file 是相对题目目录的路径；附件池的条目在 pool/pool.yaml
type AttachmentYAML struct {
	Name           string `yaml:"name"`
	Type           string `yaml:"type"`
	File           string `yaml:"file,omitempty"`
	URL            string `yaml:"url,omitempty"`
	GenerateScript string `yaml:"generate_script,omitempty"`
}

// PoolEntryYAML 附件池条目，file 是 pool/files/ 下的文件名
type PoolEntryYAML struct {
	Flag string `yaml:"flag"`
	File string `yaml:"file"`
}

// GameYAML game/game.yaml
type GameYAML struct {
	Name                 string      `yaml:"name"`
	Summary              string      `yaml:"summary,omitempty"`
	StartTime            time.Time   `yaml:"start_time"`
	EndTime              time.Time   `yaml:"end_time"`
	PracticeMode         bool        `yaml:"practice_mode,omitempty"`
	TeamPolicy           string      `yaml:"team_policy"`
	TeamNumberLimit      int32       `yaml:"team_number_limit,omitempty"`
	ContainerNumberLimit int32       `yaml:"container_number_limit,omitempty"`
	RequireInviteCode    bool        `yaml:"require_invite_code,omitempty"`
	GroupInviteCode      bool        `yaml:"group_invite_code,omitempty"`
	ScoreboardEnabled    bool        `yaml:"scoreboard_enabled,omitempty"`
	FirstBloodReward     int64       `yaml:"first_blood_reward,omitempty"`
	SecondBloodReward    int64       `yaml:"second_blood_reward,omitempty"`
	ThirdBloodReward     int64       `yaml:"third_blood_reward,omitempty"`
	RequireWp            bool        `yaml:"require_wp,omitempty"`
	WpStartTime          *time.Time  `yaml:"wp_start_time,omitempty"`
	WpExpireTime         time.Time   `yaml:"wp_expire_time"`
	WpFormats            []string    `yaml:"wp_formats,omitempty"`
	WpMaxSize            int32       `yaml:"wp_max_size,omitempty"`
	Stages               []StageYAML `yaml:"stages,omitempty"`
	Poster               string      `yaml:"poster,omitempty"`
	IconLight            string      `yaml:"icon_light,omitempty"`
	IconDark             string      `yaml:"icon_dark,omitempty"`
	Groups               []GroupYAML `yaml:"groups,omitempty"`
}

type StageYAML struct {
	Name      string    `yaml:"name"`
	StartTime time.Time `yaml:"start_time"`
	EndTime   time.Time `yaml:"end_time"`
}

type GroupYAML struct {
	Name        string `yaml:"name"`
	Description string `yaml:"description,omitempty"`
}

// GameChallengeYAML game/challenges.yaml 中的一项。judge 只在和题库不同时出现
type GameChallengeYAML struct {
	Slug         string     `yaml:"slug"`
	Score        float64    `yaml:"score"`
	MinimalScore float64    `yaml:"minimal_score"`
	Difficulty   float64    `yaml:"difficulty"`
	BloodReward  bool       `yaml:"blood_reward,omitempty"`
	Visible      bool       `yaml:"visible,omitempty"`
	Stage        string     `yaml:"stage,omitempty"`
	Hints        []HintYAML `yaml:"hints,omitempty"`
	Judge        *JudgeYAML `yaml:"judge,omitempty"`
}

type HintYAML struct {
	Content     string     `yaml:"content"`
	Visible     bool       `yaml:"visible,omitempty"`
	ReleaseTime *time.Time `yaml:"release_time,omitempty"`
}

type NoticeYAML struct {
	Title   string    `yaml:"title"`
	Content string    `yaml:"content"`
	Time    time.Time `yaml:"time"`
}

// Challenge 一道题目的目录
type Challenge struct {
	Slug        string
	Category    string // 目录里的分类，小写
	Config      ChallengeYAML
	Description string
	Script      string
	Pool        []PoolEntryYAML
	// Files 目录内的文件（相对题目目录的路径）。导出时值为 file_id，导入时值为文件在包内的完整路径
	Files map[string]string
}

// Dir 题目目录在包内的路径
func (c *Challenge) Dir() string {
	return ChallengesDir + "/" + c.Category + "/" + c.Slug
}

// Game 比赛目录
type Game struct {
	Config      GameYAML
	Description string
	Challenges  []GameChallengeYAML
	Notices     []NoticeYAML
	Scripts     map[string]string // 标识 -> 评测脚本
	// Files game/ 下引用的文件（相对 game/ 的路径），值的含义同 Challenge.Files
	Files map[string]string
}

// Pack 整个题目包
type Pack struct {
	Challenges []*Challenge
	Game       *Game
}

// Error 指出出错的文件和字段
type Error struct {
	Path string
	Msg  string
}

func (e *Error) Error() string {
	return e.Path + ": " + e.Msg
}

func errorf(path, format string, args ...any) error {
	return &Error{Path: path, Msg: fmt.Sprintf(format, args...)}
}

// 枚举在包里用小写的短名称
var (
	flagTypes = map[models.FlagType]string{
		models.FlagTypeStatic:         "static",
		models.FlagTypeDynamic:        "dynamic",
		models.FlagTypeAttachmentPool: "pool",
	}
	judgeTypes = map[models.JudgeType]string{
		models.JudgeTypeDynamic: "dynamic",
		models.JudgeTypeScript:  "script",
	}
	attachmentTypes = map[models.AttachmentType]string{
		models.AttachmentTypeStaticFile:     "static",
		models.AttachmentTypeDynamicFile:    "dynamic",
		models.AttachmentTypeRemoteFile:     "remote",
		models.AttachmentTypeAttachmentPool: "pool",
	}
	teamPolicies = map[models.TeamPolicy]string{
		models.TeamPolicyAuto:   "auto",
		models.TeamPolicyManual: "manual",
	}
	categories = []models.ChallengeCategory{
		models.CategoryWEB, models.CategoryPWN, models.CategoryREVERSE, models.CategoryMISC, models.CategoryCRYPTO,
		models.CategoryPPC, models.CategoryAI, models.CategoryBLOCKCHAIN, models.CategoryIOT, models.CategoryMOBILE,
		models.CategoryOSINT, models.CategoryFORENSICS, models.CategoryPENTEST, models.CategoryOTHER,
	}
)

func lookup[K comparable](m map[K]string, name string) (K, bool) {
	for k, v := range m {
		if v == name {
			return k, true
		}
	}
	var zero K
	return zero, false
}

func names[K comparable](m map[K]string) string {
	out := make([]string, 0, len(m))
	for _, v := range m {
		out = append(out, v)
	}
	return strings.Join(sortedStrings(out), ", ")
}

func categoryName(c models.ChallengeCategory) string {
	return strings.ToLower(string(c))
}

func parseCategory(name string) (models.ChallengeCategory, bool) {
	for _, c := range categories {
		if categoryName(c) == name {
			return c, true
		}
	}
	return "", false
}
