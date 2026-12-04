package controllers

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/nicksnyder/go-i18n/v2/i18n"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"a1ctf/src/db/models"
	attachmentpool "a1ctf/src/utils/attachment_pool"
	challengepack "a1ctf/src/utils/challenge_pack"
	dbtool "a1ctf/src/utils/db_tool"
	i18ntool "a1ctf/src/utils/i18n_tool"
	k8stool "a1ctf/src/utils/k8s_tool"
	"a1ctf/src/utils/slug"
)

// 导入导出使用结构化的题目包（见 utils/challenge_pack），以 zip 上传和下载。
// 导入时题目按标识和题库比较：内容相同复用题库题目，标识相同内容不同时加序号后缀新建，没有则新建；
// 比赛一律新建、默认隐藏，名称加 [import] 前缀。
const (
	ImportedGamePrefix = "[import]"

	importMaxFileSize  = 1 << 30 // 单个文件解压后上限 1GiB
	importMaxTotalSize = 4 << 30 // 解压后总大小上限 4GiB
)

func exportFailed(c *gin.Context) {
	c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "ExportFailed"})})
}

// exportFileName 导出文件名：名称-YYYYMMDD.zip
func exportFileName(name string) string {
	name = strings.Map(func(r rune) rune {
		if r < 0x20 || strings.ContainsRune(`/\:*?"<>|`, r) {
			return '_'
		}
		return r
	}, strings.TrimSpace(name))
	if name == "" {
		name = "export"
	}
	return fmt.Sprintf("%s-%s.zip", name, time.Now().Format("20060102"))
}

func loadUploads(ids []string) (map[string]models.Upload, error) {
	uploads := map[string]models.Upload{}
	if len(ids) == 0 {
		return uploads, nil
	}
	var rows []models.Upload
	if err := dbtool.DB().Where("file_id IN ?", ids).Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, r := range rows {
		uploads[r.FileID] = r
	}
	return uploads, nil
}

// buildChallenges 题目去重后转换为题目目录
func buildChallenges(challenges []models.Challenge) []*challengepack.Challenge {
	seen := map[int64]bool{}
	out := make([]*challengepack.Challenge, 0, len(challenges))
	for i := range challenges {
		ch := &challenges[i]
		if ch.ChallengeID != nil {
			if seen[*ch.ChallengeID] {
				continue
			}
			seen[*ch.ChallengeID] = true
		}
		out = append(out, challengepack.BuildChallenge(ch))
	}
	return out
}

// writePackResponse 把题目包写成 zip 返回
func writePackResponse(c *gin.Context, filename string, p *challengepack.Pack) {
	ids := []string{}
	for _, ch := range p.Challenges {
		for _, id := range ch.Files {
			ids = append(ids, id)
		}
	}
	if p.Game != nil {
		for _, id := range p.Game.Files {
			ids = append(ids, id)
		}
	}
	uploads, err := loadUploads(ids)
	if err != nil {
		exportFailed(c)
		return
	}

	c.Header("Content-Type", "application/zip")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"; filename*=UTF-8''%s", "export.zip", url.PathEscape(filename)))
	c.Status(http.StatusOK)
	zw := zip.NewWriter(c.Writer)
	defer zw.Close()
	_ = challengepack.Write(zw, p, func(id string) (io.ReadCloser, error) {
		up, ok := uploads[id]
		if !ok {
			return nil, fs.ErrNotExist
		}
		return os.Open(up.FilePath)
	})
}

// AdminExportGame 导出比赛：比赛设置、分组、比赛题目设置、公告以及用到的题库题目和文件
func AdminExportGame(c *gin.Context) {
	game := c.MustGet("game").(models.Game)

	var groups []models.GameGroup
	var gameChallenges []models.GameChallenge
	var notices []models.Notice
	if err := dbtool.DB().Where("game_id = ?", game.GameID).Order("display_order, group_id").Find(&groups).Error; err != nil {
		exportFailed(c)
		return
	}
	if err := dbtool.DB().Preload("Challenge").Where("game_id = ?", game.GameID).Order("ingame_id").Find(&gameChallenges).Error; err != nil {
		exportFailed(c)
		return
	}
	// 只导出管理员发布的公告，一二三血、新题目、新提示等通知由比赛过程自动产生，不导出
	if err := dbtool.DB().Where("game_id = ? AND notice_category = ?", game.GameID, models.NoticeNewAnnounce).Order("create_time, notice_id").Find(&notices).Error; err != nil {
		exportFailed(c)
		return
	}

	assetIDs := []string{}
	for _, u := range []*string{game.Poster, game.GameIconLight, game.GameIconDark} {
		if id := challengepack.DownloadURLFileID(u); id != "" {
			assetIDs = append(assetIDs, id)
		}
	}
	assets, err := loadUploads(assetIDs)
	if err != nil {
		exportFailed(c)
		return
	}

	challenges := make([]models.Challenge, 0, len(gameChallenges))
	for _, gc := range gameChallenges {
		challenges = append(challenges, gc.Challenge)
	}
	p := &challengepack.Pack{
		Challenges: buildChallenges(challenges),
		Game:       challengepack.BuildGame(&game, groups, gameChallenges, notices, assets),
	}
	writePackResponse(c, exportFileName(game.Name), p)
}

// AdminExportChallenges 导出题库题目，ids 为逗号分隔的题目 id
func AdminExportChallenges(c *gin.Context) {
	ids := make([]int64, 0)
	for _, s := range strings.Split(c.Query("ids"), ",") {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		id, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "InvalidChallengeID"})})
			return
		}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "InvalidChallengeID"})})
		return
	}

	var challenges []models.Challenge
	if err := dbtool.DB().Where("challenge_id IN ?", ids).Order("challenge_id").Find(&challenges).Error; err != nil {
		exportFailed(c)
		return
	}
	name := "challenges"
	if len(challenges) == 1 {
		name = challenges[0].Slug
	}
	writePackResponse(c, exportFileName(name), &challengepack.Pack{Challenges: buildChallenges(challenges)})
}

// storedFile 导入时从包里复制出来的一个文件
type storedFile struct {
	upload models.Upload
	used   bool
}

// packFiles 导入时复制到上传目录的文件，按包内完整路径索引
type packFiles map[string]*storedFile

func (f packFiles) remove(onlyUnused bool) {
	for _, s := range f {
		if !onlyUnused || !s.used {
			os.Remove(s.upload.FilePath)
		}
	}
}

// copyPackFiles 把包里引用到的文件复制到上传目录并计算哈希
func copyPackFiles(fsys fs.FS, p *challengepack.Pack, userID string) (packFiles, error) {
	paths := map[string]bool{}
	for _, ch := range p.Challenges {
		for _, full := range ch.Files {
			paths[full] = true
		}
	}
	if p.Game != nil {
		for _, full := range p.Game.Files {
			paths[full] = true
		}
	}
	if err := os.MkdirAll(poolUploadDir, 0755); err != nil {
		return nil, err
	}

	files := packFiles{}
	total := int64(0)
	for full := range paths {
		in, err := fsys.Open(full)
		if err != nil {
			files.remove(false)
			return nil, &challengepack.Error{Path: full, Msg: err.Error()}
		}
		newID := uuid.NewString()
		savedPath := filepath.Join(poolUploadDir, newID)
		out, err := os.Create(savedPath)
		if err != nil {
			in.Close()
			files.remove(false)
			return nil, err
		}
		hasher := sha256.New()
		// 不信任 zip 头部中的大小，实际读取时再限制
		n, err := io.Copy(io.MultiWriter(out, hasher), io.LimitReader(in, importMaxFileSize+1))
		in.Close()
		out.Close()
		total += n
		fileType := mime.TypeByExtension(path.Ext(full))
		if fileType == "" {
			fileType = "application/octet-stream"
		}
		files[full] = &storedFile{upload: models.Upload{
			FileID:     newID,
			UserID:     userID,
			FileName:   path.Base(full),
			FilePath:   savedPath,
			FileHash:   hex.EncodeToString(hasher.Sum(nil)),
			FileType:   fileType,
			FileSize:   n,
			UploadTime: time.Now().UTC(),
		}}
		if err == nil && (n > importMaxFileSize || total > importMaxTotalSize) {
			err = &challengepack.Error{Path: full, Msg: "file is too large"}
		}
		if err != nil {
			files.remove(false)
			return nil, err
		}
	}
	return files, nil
}

// diskHashes 计算题库里上传文件的内容哈希，数据库没有记录哈希时读文件计算
type diskHashes struct {
	cache map[string]string
}

func (d *diskHashes) hash(tx *gorm.DB, fileID string) string {
	if h, ok := d.cache[fileID]; ok {
		return h
	}
	h := "missing:" + fileID
	var up models.Upload
	if err := tx.Where("file_id = ?", fileID).First(&up).Error; err == nil {
		if up.FileHash != "" {
			h = up.FileHash
		} else if f, err := os.Open(up.FilePath); err == nil {
			hasher := sha256.New()
			if _, err := io.Copy(hasher, f); err == nil {
				h = hex.EncodeToString(hasher.Sum(nil))
			}
			f.Close()
		}
	}
	d.cache[fileID] = h
	return h
}

// importedChallenge 包里的一道题目及其校验好的题库题目
type importedChallenge struct {
	dir         *challengepack.Challenge
	model       models.Challenge
	fingerprint string
}

type renamedSlug struct {
	From string `json:"from"`
	To   string `json:"to"`
}

type importResult struct {
	Type               string        `json:"type"`
	ChallengeCount     int           `json:"challenge_count"`
	Created            int           `json:"created"`
	Skipped            int           `json:"skipped"`
	Renamed            []renamedSlug `json:"renamed"`
	GameID             int64         `json:"game_id,omitempty"`
	GameName           string        `json:"game_name,omitempty"`
	GameChallengeCount int           `json:"game_challenge_count,omitempty"`
	NoticeCount        int           `json:"notice_count,omitempty"`
}

// prepareImport 转换并校验包里的所有题目，返回已翻译的错误信息
func prepareImport(c *gin.Context, p *challengepack.Pack, files packFiles) ([]importedChallenge, error) {
	out := make([]importedChallenge, 0, len(p.Challenges))
	for _, dir := range p.Challenges {
		dir := dir
		cfgPath := dir.Dir() + "/" + challengepack.ChallengeConfigName
		model := challengepack.ToChallenge(dir, func(rel string) string { return files[dir.Files[rel]].upload.FileID })
		if err := k8stool.ValidContainerConfig(*model.ContainerConfig); err != nil {
			return nil, &challengepack.Error{Path: cfgPath, Msg: err.Error()}
		}
		if err := attachmentpool.Validate(&model); err != nil {
			return nil, &challengepack.Error{Path: cfgPath, Msg: i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: err.Error()})}
		}
		if msg := validateJudgeScript(c, model.JudgeConfig, model.FlagType); msg != "" {
			return nil, &challengepack.Error{Path: cfgPath, Msg: msg}
		}
		fp := challengepack.Fingerprint(dir, func(rel string) string { return files[dir.Files[rel]].upload.FileHash })
		out = append(out, importedChallenge{dir: dir, model: model, fingerprint: fp})
	}
	return out, nil
}

// importChallenges 按标识把题目写入题库，返回标识 -> 题库题目（包含复用的题目）
func importChallenges(tx *gorm.DB, items []importedChallenge, files packFiles, result *importResult) (map[string]models.Challenge, error) {
	hashes := &diskHashes{cache: map[string]string{}}
	bySlug := map[string]models.Challenge{}
	for _, item := range items {
		var existing models.Challenge
		err := tx.Where("slug = ?", item.dir.Slug).First(&existing).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
		model := item.model
		if err == nil {
			lib := challengepack.BuildChallenge(&existing)
			if challengepack.Fingerprint(lib, func(rel string) string { return hashes.hash(tx, lib.Files[rel]) }) == item.fingerprint {
				bySlug[item.dir.Slug] = existing
				result.Skipped++
				continue
			}
			model.Slug, err = slug.Unique(item.dir.Slug, func(s string) (bool, error) { return slugTaken(tx, s, nil) })
			if err != nil {
				return nil, err
			}
			result.Renamed = append(result.Renamed, renamedSlug{From: item.dir.Slug, To: model.Slug})
		}
		model.ChallengeID = nil
		model.CreateTime = time.Now().UTC()
		model.UpdatedAt = model.CreateTime.Truncate(time.Microsecond)
		if err := tx.Omit(clause.Associations).Create(&model).Error; err != nil {
			return nil, err
		}
		for _, full := range item.dir.Files {
			files[full].used = true
		}
		bySlug[item.dir.Slug] = model
		result.Created++
	}
	return bySlug, nil
}

// importGame 新建比赛：题目引用包里的题目或题库里同标识的题目
func importGame(c *gin.Context, tx *gorm.DB, g *challengepack.Game, bySlug map[string]models.Challenge, files packFiles, result *importResult) error {
	game, groups, notices := challengepack.ToGame(g, func(rel string) string {
		f := files[g.Files[rel]]
		f.used = true
		return f.upload.FileID
	})
	game.Name = ImportedGamePrefix + game.Name

	challenges := make([]models.GameChallenge, 0, len(g.Challenges))
	for i, item := range g.Challenges {
		ch, ok := bySlug[item.Slug]
		if !ok {
			if err := tx.Where("slug = ?", item.Slug).First(&ch).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return &challengepack.Error{Path: challengepack.GameChallengesName, Msg: fmt.Sprintf("[%d].slug %q is not in the pack or the challenge library", i, item.Slug)}
				}
				return err
			}
		}
		gc := challengepack.ToGameChallenge(item, *ch.ChallengeID, g.Scripts[item.Slug])
		if gc.JudgeConfig == nil {
			gc.JudgeConfig = ch.JudgeConfig
		} else if msg := validateJudgeScript(c, gc.JudgeConfig, ch.FlagType); msg != "" {
			return &challengepack.Error{Path: challengepack.GameChallengesName, Msg: fmt.Sprintf("[%d].judge: %s", i, msg)}
		}
		challenges = append(challenges, gc)
	}

	created, err := createCopiedGame(tx, game, groups, challenges)
	if err != nil {
		return err
	}
	for _, n := range notices {
		n.GameID = created.GameID
		if err := tx.Create(&n).Error; err != nil {
			return err
		}
	}
	// 确认比赛题目全部建好，避免出现没有题目的新比赛
	var count int64
	if err := tx.Model(&models.GameChallenge{}).Where("game_id = ?", created.GameID).Count(&count).Error; err != nil {
		return err
	}
	if count != int64(len(challenges)) {
		return fmt.Errorf("imported %d game challenges, expected %d", count, len(challenges))
	}
	result.GameID = created.GameID
	result.GameName = created.Name
	result.GameChallengeCount = len(challenges)
	result.NoticeCount = len(notices)
	return nil
}

// AdminImport 导入题目包或比赛包（multipart 字段 file）
func AdminImport(c *gin.Context) {
	user := c.MustGet("user").(models.User)
	invalid := func(err error) {
		msg := i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "ImportArchiveInvalid"})
		var perr *challengepack.Error
		if errors.As(err, &perr) {
			msg = perr.Error()
		}
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": msg})
	}

	fh, err := c.FormFile("file")
	if err != nil {
		invalid(err)
		return
	}
	f, err := fh.Open()
	if err != nil {
		invalid(err)
		return
	}
	defer f.Close()
	zr, err := zip.NewReader(f, fh.Size)
	if err != nil {
		invalid(err)
		return
	}
	fsys, err := challengepack.Root(zr)
	if err != nil {
		invalid(err)
		return
	}
	p, err := challengepack.Read(fsys)
	if err != nil {
		invalid(err)
		return
	}

	files, err := copyPackFiles(fsys, p, user.UserID)
	if err != nil {
		invalid(err)
		return
	}
	items, err := prepareImport(c, p, files)
	if err != nil {
		files.remove(false)
		invalid(err)
		return
	}

	result := importResult{Type: "challenges", ChallengeCount: len(items), Renamed: []renamedSlug{}}
	if p.Game != nil {
		result.Type = "game"
	}
	err = dbtool.DB().Transaction(func(tx *gorm.DB) error {
		bySlug, err := importChallenges(tx, items, files, &result)
		if err != nil {
			return err
		}
		if p.Game != nil {
			if err := importGame(c, tx, p.Game, bySlug, files, &result); err != nil {
				return err
			}
		}
		rows := make([]models.Upload, 0, len(files))
		for _, s := range files {
			if s.used {
				rows = append(rows, s.upload)
			}
		}
		if len(rows) > 0 {
			return tx.Create(&rows).Error
		}
		return nil
	})
	if err != nil {
		files.remove(false)
		var perr *challengepack.Error
		if errors.As(err, &perr) {
			invalid(err)
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "ImportFailed"})})
		return
	}
	// 复用题库题目时包里的文件没有用到
	files.remove(true)
	c.JSON(http.StatusOK, gin.H{"code": 200, "data": result})
}
