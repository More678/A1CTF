// Package judgescriptstore 把评测脚本存成上传文件：数据库的 judge_config 里只记文件 ID，
// 脚本内容和从脚本读出的配置（PARTS / DECAY / BLOOD / FLAG）在读取 judge_config 时按文件 ID 现读。
//
// 文件 ID 由脚本内容算出（UUID v5），内容相同的脚本只存一份；文件写入后不再修改，
// 所以读出的脚本和解析结果可以按文件 ID 一直缓存。修改脚本会生成新文件，旧文件保留。
package judgescriptstore

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"a1ctf/src/db/models"
	dbtool "a1ctf/src/utils/db_tool"
	judgescript "a1ctf/src/utils/judge_script"

	"github.com/google/uuid"
	"gorm.io/gorm/clause"
)

const (
	// FileName 评测脚本在 uploads 表里的文件名
	FileName = "judge.js"
	fileType = "text/javascript"
)

// Dir 评测脚本文件所在目录，和其他上传文件放在一起
var Dir = "./data/uploads/files"

// namespace 计算文件 ID 用的 UUID 命名空间
var namespace = uuid.MustParse("6f1d3c52-2a7e-4b8e-9d0a-5c3e1f7a9b24")

var cache sync.Map // fileID -> *models.JudgeScriptFile

func init() {
	models.LoadJudgeScript = Load
}

// FileID 脚本内容对应的文件 ID
func FileID(script string) string {
	return uuid.NewSHA1(namespace, []byte(script)).String()
}

func filePath(fileID string) string {
	return filepath.Join(Dir, fileID)
}

// Save 保存脚本文件并在 uploads 表登记，返回文件 ID。同样内容的脚本已经存过时直接返回
func Save(userID string, script string) (string, error) {
	fileID := FileID(script)
	path := filePath(fileID)

	if existing, err := os.ReadFile(path); err != nil || string(existing) != script {
		if err := os.MkdirAll(Dir, 0755); err != nil {
			return "", fmt.Errorf("create judge script dir: %w", err)
		}
		tmp := path + ".tmp"
		if err := os.WriteFile(tmp, []byte(script), 0644); err != nil {
			return "", fmt.Errorf("write judge script: %w", err)
		}
		if err := os.Rename(tmp, path); err != nil {
			_ = os.Remove(tmp)
			return "", fmt.Errorf("write judge script: %w", err)
		}
	}

	sum := sha256.Sum256([]byte(script))
	upload := models.Upload{
		FileID:     fileID,
		UserID:     userID,
		FileName:   FileName,
		FilePath:   path,
		FileHash:   hex.EncodeToString(sum[:]),
		FileType:   fileType,
		FileSize:   int64(len(script)),
		UploadTime: time.Now().UTC(),
	}
	if err := dbtool.DB().Clauses(clause.OnConflict{DoNothing: true}).Create(&upload).Error; err != nil {
		return "", fmt.Errorf("save judge script record: %w", err)
	}
	return fileID, nil
}

// Load 按文件 ID 读出脚本和脚本里声明的配置，结果会缓存
func Load(fileID string) (*models.JudgeScriptFile, error) {
	if v, ok := cache.Load(fileID); ok {
		return v.(*models.JudgeScriptFile), nil
	}
	data, err := os.ReadFile(filePath(fileID))
	if err != nil {
		return nil, fmt.Errorf("read judge script %s: %w", fileID, err)
	}
	f := Parse(string(data))
	cache.Store(fileID, f)
	return f, nil
}

// Parse 读出脚本里声明的配置。脚本保存前已经校验过，解析失败时只返回脚本内容
func Parse(script string) *models.JudgeScriptFile {
	f := &models.JudgeScriptFile{Script: script}
	meta, err := judgescript.Inspect(script)
	if err != nil {
		return f
	}
	f.Flag = meta.Flag
	if len(meta.Parts) > 0 {
		for _, p := range meta.Parts {
			f.Parts = append(f.Parts, models.JudgePart{ID: p.ID, Name: p.Name, Ratio: p.Ratio, Flag: p.Flag})
		}
		f.DecayMode = meta.DecayMode
		f.BloodMode = meta.BloodMode
	}
	return f
}

// MoveInlineScripts 把旧数据里直接存在 judge_config 中的脚本转存成文件，启动时执行，可以重复执行。
// 脚本文件记在第一个管理员名下；没有管理员时跳过，旧数据照常可用
func MoveInlineScripts() (int, error) {
	var admin models.User
	if err := dbtool.DB().Where("role = ?", models.UserRoleAdmin).Order("register_time").First(&admin).Error; err != nil {
		return 0, fmt.Errorf("find admin user: %w", err)
	}

	moved := 0
	var challenges []models.Challenge
	if err := dbtool.DB().Select("challenge_id", "judge_config").
		Where("jsonb_exists(judge_config, 'judge_script')").Find(&challenges).Error; err != nil {
		return moved, err
	}
	for _, ch := range challenges {
		cfg, err := externalize(admin.UserID, ch.JudgeConfig)
		if err != nil {
			return moved, err
		}
		if err := dbtool.DB().Model(&models.Challenge{}).Where("challenge_id = ?", ch.ChallengeID).Update("judge_config", cfg).Error; err != nil {
			return moved, err
		}
		moved++
	}

	var gameChallenges []models.GameChallenge
	if err := dbtool.DB().Select("ingame_id", "judge_config").
		Where("jsonb_exists(judge_config, 'judge_script')").Find(&gameChallenges).Error; err != nil {
		return moved, err
	}
	for _, gc := range gameChallenges {
		cfg, err := externalize(admin.UserID, gc.JudgeConfig)
		if err != nil {
			return moved, err
		}
		if err := dbtool.DB().Model(&models.GameChallenge{}).Where("ingame_id = ?", gc.IngameID).Update("judge_config", cfg).Error; err != nil {
			return moved, err
		}
		moved++
	}
	return moved, nil
}

// externalize 把配置里的脚本存成文件，返回只引用文件的配置；不是脚本匹配的配置去掉残留的脚本内容
func externalize(userID string, cfg *models.JudgeConfig) (*models.JudgeConfig, error) {
	if cfg == nil {
		return nil, errors.New("empty judge config")
	}
	out := *cfg
	if out.JudgeType != models.JudgeTypeScript || out.JudgeScript == nil {
		out.JudgeScript = nil
		out.ScriptFileID = ""
		return &out, nil
	}
	fileID, err := Save(userID, *out.JudgeScript)
	if err != nil {
		return nil, err
	}
	out.ScriptFileID = fileID
	return &out, nil
}
