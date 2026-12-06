package models

import (
	k8stool "a1ctf/src/utils/k8s_tool"
	"database/sql/driver"
	"errors"
	"time"

	"github.com/bytedance/sonic"
)

const TableNameChallenge = "challenges"

type AttachmentType string

const (
	AttachmentTypeStaticFile  AttachmentType = "STATICFILE"
	AttachmentTypeDynamicFile AttachmentType = "DYNAMICFILE"
	AttachmentTypeRemoteFile  AttachmentType = "REMOTEFILE"
	// AttachmentTypeAttachmentPool 附件池：出题人预先上传 N 个文件，每个文件对应一个 flag，按队伍分配
	AttachmentTypeAttachmentPool AttachmentType = "ATTACHMENTPOOR"
)

// AttachmentPoolEntry 附件池中的一个条目
type AttachmentPoolEntry struct {
	FileID string `json:"file_id"`
	Flag   string `json:"flag"`
	// FileName 导入时的原始文件名，只给管理端展示（选手下载时用附件名称）
	FileName string `json:"file_name,omitempty"`
}

type AttachmentConfig struct {
	AttachName     string         `json:"attach_name"`
	AttachType     AttachmentType `json:"attach_type"`
	AttachURL      *string        `json:"attach_url,omitempty"`
	AttachHash     *string        `json:"attach_hash,omitempty"`
	DownloadHash   *string        `json:"download_hash,omitempty"`
	GenerateScript *string        `json:"generate_script,omitempty"`
	// Pool 仅 ATTACHMENTPOOR 类型使用
	Pool []AttachmentPoolEntry `json:"pool,omitempty"`
}

type AttachmentConfigs []AttachmentConfig

func (e AttachmentConfigs) Value() (driver.Value, error) {
	return sonic.Marshal(e)
}

func (e *AttachmentConfigs) Scan(value interface{}) error {
	b, ok := value.([]byte)
	if !ok {
		return errors.New("type assertion to []byte failed")
	}
	return sonic.Unmarshal(b, e)
}

type JudgeType string

const (
	JudgeTypeDynamic JudgeType = "DYNAMIC"
	JudgeTypeScript  JudgeType = "SCRIPT"
)

func (e JudgeType) Value() (driver.Value, error) {
	return sonic.Marshal(e)
}

func (e *JudgeType) Scan(value interface{}) error {
	b, ok := value.([]byte)
	if !ok {
		return errors.New("type assertion to []byte failed")
	}
	return sonic.Unmarshal(b, e)
}

type JudgeConfig struct {
	JudgeType JudgeType `json:"judge_type"`
	// JudgeScript 评测脚本内容。数据库里只存 ScriptFileID，读出时按文件 ID 填回
	JudgeScript *string `json:"judge_script,omitempty"`
	// ScriptFileID 评测脚本文件（uploads 表）的 ID，保存题目时由后端写入
	ScriptFileID string  `json:"script_file_id,omitempty"`
	FlagTemplate *string `json:"flag_template,omitempty"`
	// Leet 动态 Flag 生成时是否对 flag 内容做 leet 变换，不填视为开启
	Leet *bool `json:"leet,omitempty"`

	// 以下字段从评测脚本的 PARTS / DECAY / BLOOD 常量读出，不由前端填写，也不存进数据库
	Parts     []JudgePart `json:"parts,omitempty"`
	DecayMode string      `json:"decay_mode,omitempty"`
	BloodMode string      `json:"blood_mode,omitempty"`
}

// JudgePart 分段得分题目的一个分段
type JudgePart struct {
	ID    string  `json:"id"`
	Name  string  `json:"name"`
	Ratio float64 `json:"ratio"`
	// Flag 该段的动态 flag 模板（脚本 PARTS 中的 flag 字段），为空表示该段不生成动态 flag
	Flag string `json:"flag,omitempty"`
}

const (
	// PartModeWhole 按完整解出（交全所有分段）计算衰减 / 血分
	PartModeWhole = "whole"
	// PartModePart 每个分段单独计算衰减 / 血分
	PartModePart = "part"
)

// LeetEnabled 生成动态 flag 时是否做 leet 变换，没有配置时开启
func (e *JudgeConfig) LeetEnabled() bool {
	return e == nil || e.Leet == nil || *e.Leet
}

// IsPartial 是否为分段得分题目
func (e *JudgeConfig) IsPartial() bool {
	return e != nil && e.JudgeType == JudgeTypeScript && len(e.Parts) > 0
}

// PartFlagTemplates 声明了动态 flag 模板的分段（分段 id -> 模板），没有则返回 nil
func (e *JudgeConfig) PartFlagTemplates() map[string]string {
	if !e.IsPartial() {
		return nil
	}
	var templates map[string]string
	for _, p := range e.Parts {
		if p.Flag == "" {
			continue
		}
		if templates == nil {
			templates = make(map[string]string)
		}
		templates[p.ID] = p.Flag
	}
	return templates
}

// MissingPartFlags 队伍 flag 是否还缺少某些分段的动态 flag
func (e *JudgeConfig) MissingPartFlags(teamFlag *TeamFlag) bool {
	for id := range e.PartFlagTemplates() {
		if teamFlag == nil || teamFlag.PartFlags[id] == "" {
			return true
		}
	}
	return false
}

// FindPart 按 id 查找分段
func (e *JudgeConfig) FindPart(id string) *JudgePart {
	if e == nil {
		return nil
	}
	for i := range e.Parts {
		if e.Parts[i].ID == id {
			return &e.Parts[i]
		}
	}
	return nil
}

// JudgeScriptFile 评测脚本文件的内容和脚本里声明的配置
type JudgeScriptFile struct {
	Script    string
	Flag      string
	Parts     []JudgePart
	DecayMode string
	BloodMode string
}

// LoadJudgeScript 按文件 ID 读出评测脚本，由 judge_script_store 包注册
var LoadJudgeScript func(fileID string) (*JudgeScriptFile, error)

// storedJudgeConfig 脚本已经存成文件时写进数据库的评测配置：只引用脚本文件，脚本里的配置读出时现读
type storedJudgeConfig struct {
	JudgeType    JudgeType `json:"judge_type"`
	ScriptFileID string    `json:"script_file_id,omitempty"`
	FlagTemplate *string   `json:"flag_template,omitempty"`
	Leet         *bool     `json:"leet,omitempty"`
}

// Value 写进数据库。脚本匹配且脚本已存成文件时只写文件 ID；脚本里声明了 FLAG 时 flag 模板也不写，读出时从脚本取。
// 脚本还没存成文件（或内容和文件不一致）时按原样写入，启动时会被转存成文件
func (e JudgeConfig) Value() (driver.Value, error) {
	s := storedJudgeConfig{JudgeType: e.JudgeType, FlagTemplate: e.FlagTemplate, Leet: e.Leet}
	if e.JudgeType != JudgeTypeScript {
		return sonic.Marshal(s)
	}
	if e.ScriptFileID == "" || LoadJudgeScript == nil {
		return sonic.Marshal(e)
	}
	file, err := LoadJudgeScript(e.ScriptFileID)
	if err != nil || (e.JudgeScript != nil && *e.JudgeScript != file.Script) {
		if e.JudgeScript == nil {
			// 文件读不到也没有脚本内容，保留文件引用
			s.ScriptFileID = e.ScriptFileID
			return sonic.Marshal(s)
		}
		inline := e
		inline.ScriptFileID = ""
		return sonic.Marshal(inline)
	}
	s.ScriptFileID = e.ScriptFileID
	if file.Flag != "" {
		s.FlagTemplate = nil
	}
	return sonic.Marshal(s)
}

func (e *JudgeConfig) Scan(value interface{}) error {
	b, ok := value.([]byte)
	if !ok {
		return errors.New("type assertion to []byte failed")
	}
	if err := sonic.Unmarshal(b, e); err != nil {
		return err
	}
	e.loadScriptFile()
	return nil
}

// loadScriptFile 按文件 ID 填回脚本内容和脚本里声明的配置。文件读不到时脚本为空，评测会报错
func (e *JudgeConfig) loadScriptFile() {
	if e.JudgeType != JudgeTypeScript || e.ScriptFileID == "" || LoadJudgeScript == nil {
		return
	}
	file, err := LoadJudgeScript(e.ScriptFileID)
	if err != nil {
		return
	}
	script := file.Script
	e.JudgeScript = &script
	e.Parts = append([]JudgePart(nil), file.Parts...)
	e.DecayMode = file.DecayMode
	e.BloodMode = file.BloodMode
	if file.Flag != "" {
		flag := file.Flag
		e.FlagTemplate = &flag
	}
}

type ChallengeCategory string

const (
	CategoryWEB        ChallengeCategory = "WEB"
	CategoryPWN        ChallengeCategory = "PWN"
	CategoryREVERSE    ChallengeCategory = "REVERSE"
	CategoryMISC       ChallengeCategory = "MISC"
	CategoryCRYPTO     ChallengeCategory = "CRYPTO"
	CategoryPPC        ChallengeCategory = "PPC"
	CategoryAI         ChallengeCategory = "AI"
	CategoryBLOCKCHAIN ChallengeCategory = "BLOCKCHAIN"
	CategoryIOT        ChallengeCategory = "IOT"
	CategoryMOBILE     ChallengeCategory = "MOBILE"
	CategoryOSINT      ChallengeCategory = "OSINT"
	CategoryFORENSICS  ChallengeCategory = "FORENSICS"
	CategoryPENTEST    ChallengeCategory = "PENTEST"
	CategoryOTHER      ChallengeCategory = "OTHER"
)

func (e ChallengeCategory) Value() (driver.Value, error) {
	return sonic.Marshal(e)
}

func (e *ChallengeCategory) Scan(value interface{}) error {
	b, ok := value.([]byte)
	if !ok {
		return errors.New("type assertion to []byte failed")
	}
	return sonic.Unmarshal(b, e)
}

type ChallengeContainerType string

const (
	DYNAMIC_CONTAINER ChallengeContainerType = "DYNAMIC_CONTAINER"
	STATIC_CONTAINER  ChallengeContainerType = "STATIC_CONTAINER"
	NO_CONTAINER      ChallengeContainerType = "NO_CONTAINER"
)

func (e ChallengeContainerType) Value() (driver.Value, error) {
	return sonic.Marshal(e)
}

func (e *ChallengeContainerType) Scan(value interface{}) error {
	b, ok := value.([]byte)
	if !ok {
		return errors.New("type assertion to []byte failed")
	}
	return sonic.Unmarshal(b, e)
}

type FlagType string

const (
	FlagTypeDynamic FlagType = "FlagTypeDynamic"
	FlagTypeStatic  FlagType = "FlagTypeStatic"
	// FlagTypeAttachmentPool 动态Flag（附件池）：每个队伍的 flag 来自分配给它的附件池条目
	FlagTypeAttachmentPool FlagType = "FlagTypeAttachmentPool"
)

func (e FlagType) Value() (driver.Value, error) {
	return sonic.Marshal(e)
}

func (e *FlagType) Scan(value interface{}) error {
	b, ok := value.([]byte)
	if !ok {
		return errors.New("type assertion to []byte failed")
	}
	return sonic.Unmarshal(b, e)
}

// Challenge mapped from table <challenges>
type Challenge struct {
	ChallengeID     *int64                 `gorm:"column:challenge_id;primaryKey;autoIncrement:true" json:"challenge_id"`
	Name            string                 `gorm:"column:name;not null" json:"name"`
	// Slug 题库内唯一的标识，用作导出包里的目录名，格式见 utils/slug
	Slug string `gorm:"column:slug;not null" json:"slug"`
	Description     string                 `gorm:"column:description;not null" json:"description"`
	Category        ChallengeCategory      `gorm:"column:category;not null" json:"category" binding:"required,oneof=WEB PWN REVERSE MISC CRYPTO PPC AI BLOCKCHAIN IOT MOBILE OSINT FORENSICS PENTEST OTHER"`
	Attachments     AttachmentConfigs      `gorm:"column:attachments;not null" json:"attachments"`
	ContainerType   ChallengeContainerType `gorm:"column:container_type;not null" json:"container_type"`
	ContainerConfig *k8stool.A1Containers  `gorm:"column:container_config" json:"container_config"`
	CreateTime      time.Time              `gorm:"column:create_time;not null" json:"create_time"`
	JudgeConfig     *JudgeConfig           `gorm:"column:judge_config" json:"judge_config"`
	AllowWAN        bool                   `gorm:"column:allow_wan;not null" json:"allow_wan"`
	AllowDNS        bool                   `gorm:"column:allow_dns;not null" json:"allow_dns"`
	FlagType        FlagType               `gorm:"column:flag_type" json:"flag_type"`
	// UpdatedAt 只在管理员保存题目时更新，用于检测覆盖保存，不随其他写入自动更新
	UpdatedAt time.Time `gorm:"column:updated_at;default:now();autoUpdateTime:false" json:"updated_at"`
}

// TableName Challenge's table name
func (*Challenge) TableName() string {
	return TableNameChallenge
}
