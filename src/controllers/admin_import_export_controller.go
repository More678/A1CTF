package controllers

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/bytedance/sonic"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/nicksnyder/go-i18n/v2/i18n"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"a1ctf/src/db/models"
	attachmentpool "a1ctf/src/utils/attachment_pool"
	dbtool "a1ctf/src/utils/db_tool"
	i18ntool "a1ctf/src/utils/i18n_tool"
	k8stool "a1ctf/src/utils/k8s_tool"
)

// 导入导出的 zip 格式（version 2）：
//
//	manifest.json                    格式信息、比赛设置和分组、文件列表
//	challenges/<challenge_id>.json   题库题目，每道题一个文件
//	game/challenges/<challenge_id>.json  比赛题目设置（分数、提示、评测配置等），仅比赛导出
//	game/notices.json                比赛公告，仅比赛导出
//	files/<file_id>                  题目附件、附件池条目、比赛海报和图标引用到的上传文件
//
// version 1 把题目和比赛题目都放在 manifest.json 里，导入时仍然兼容。
// 导入时文件重新登记到 uploads，并把引用替换成新的 file_id；题目一律新建到题库，比赛新建并默认隐藏。
const (
	exportFormat            = "a1ctf-export"
	exportVersion           = 2
	exportTypeGame          = "game"
	exportTypeChallenges    = "challenges"
	exportManifestName      = "manifest.json"
	exportFilesDir          = "files/"
	exportChallengesDir     = "challenges/"
	exportGameChallengesDir = "game/challenges/"
	exportNoticesName       = "game/notices.json"
	fileDownloadPrefix      = "/api/file/download/"

	importMaxFileSize  = 1 << 30 // 单个文件解压后上限 1GiB
	importMaxTotalSize = 4 << 30 // 解压后总大小上限 4GiB
	importMaxManifest  = 64 << 20
)

var errImportInvalid = errors.New("ImportArchiveInvalid")

type exportFileInfo struct {
	FileName string `json:"file_name"`
	FileType string `json:"file_type"`
}

type exportGame struct {
	Game   models.Game        `json:"game"`
	Groups []models.GameGroup `json:"groups"`
	// 以下两项在 version 2 中单独存放（game/challenges/、game/notices.json），导入时读回这里
	Challenges []models.GameChallenge `json:"challenges,omitempty"`
	Notices    []models.Notice        `json:"notices,omitempty"`
}

type exportManifest struct {
	Format     string    `json:"format"`
	Version    int       `json:"version"`
	Type       string    `json:"type"`
	ExportedAt time.Time `json:"exported_at"`
	// version 2 中题目单独存放在 challenges/ 下，导入时读回这里
	Challenges []models.Challenge        `json:"challenges,omitempty"`
	Game       *exportGame               `json:"game,omitempty"`
	Files      map[string]exportFileInfo `json:"files"`
}

// archiveJSON 导出包中除 manifest 外的一个 JSON 文件
type archiveJSON struct {
	name string
	data any
}

// splitManifest 把题目、比赛题目和公告从 manifest 中拆出来，每道题一个文件，manifest 只保留比赛设置和文件列表
func splitManifest(m *exportManifest) []archiveJSON {
	entries := make([]archiveJSON, 0, len(m.Challenges)+1)
	for _, ch := range m.Challenges {
		if ch.ChallengeID == nil {
			continue
		}
		entries = append(entries, archiveJSON{fmt.Sprintf("%s%d.json", exportChallengesDir, *ch.ChallengeID), ch})
	}
	m.Challenges = nil
	if m.Game != nil {
		for _, gc := range m.Game.Challenges {
			entries = append(entries, archiveJSON{fmt.Sprintf("%s%d.json", exportGameChallengesDir, gc.ChallengeID), gc})
		}
		entries = append(entries, archiveJSON{exportNoticesName, m.Game.Notices})
		m.Game.Challenges = nil
		m.Game.Notices = nil
	}
	return entries
}

// downloadURLFileID 从 /api/file/download/<id> 形式的地址中取出 file_id
func downloadURLFileID(u *string) string {
	if u == nil || !strings.HasPrefix(*u, fileDownloadPrefix) {
		return ""
	}
	id := strings.TrimPrefix(*u, fileDownloadPrefix)
	if _, err := uuid.Parse(id); err != nil {
		return ""
	}
	return id
}

// challengeFileIDs 题目引用到的上传文件
func challengeFileIDs(ch *models.Challenge) []string {
	ids := make([]string, 0)
	for _, a := range ch.Attachments {
		if a.AttachType == models.AttachmentTypeStaticFile && a.AttachHash != nil && *a.AttachHash != "" {
			ids = append(ids, *a.AttachHash)
		}
		for _, e := range a.Pool {
			ids = append(ids, e.FileID)
		}
	}
	return ids
}

func gameFileIDs(g *models.Game) []string {
	ids := make([]string, 0)
	for _, u := range []*string{g.Poster, g.GameIconLight, g.GameIconDark} {
		if id := downloadURLFileID(u); id != "" {
			ids = append(ids, id)
		}
	}
	return ids
}

// writeExportArchive 把 manifest 和引用到的文件写成 zip
func writeExportArchive(c *gin.Context, filename string, manifest *exportManifest, fileIDs []string) {
	manifest.Format = exportFormat
	manifest.Version = exportVersion
	manifest.ExportedAt = time.Now().UTC()
	manifest.Files = map[string]exportFileInfo{}

	uploads := map[string]models.Upload{}
	if len(fileIDs) > 0 {
		var rows []models.Upload
		if err := dbtool.DB().Where("file_id IN ?", fileIDs).Find(&rows).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"code":    500,
				"message": i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "ExportFailed"}),
			})
			return
		}
		for _, r := range rows {
			uploads[r.FileID] = r
			manifest.Files[r.FileID] = exportFileInfo{FileName: r.FileName, FileType: r.FileType}
		}
	}

	entries := splitManifest(manifest)
	encoded := make([][]byte, len(entries))
	manifestBytes, err := sonic.ConfigStd.MarshalIndent(manifest, "", "  ")
	for i := 0; err == nil && i < len(entries); i++ {
		encoded[i], err = sonic.ConfigStd.MarshalIndent(entries[i].data, "", "  ")
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "ExportFailed"}),
		})
		return
	}

	c.Header("Content-Type", "application/zip")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"; filename*=UTF-8''%s", "export.zip", url.PathEscape(filename)))
	c.Status(http.StatusOK)

	zw := zip.NewWriter(c.Writer)
	defer zw.Close()

	w, err := zw.Create(exportManifestName)
	if err != nil {
		return
	}
	if _, err := w.Write(manifestBytes); err != nil {
		return
	}
	for i, e := range entries {
		w, err := zw.Create(e.name)
		if err != nil {
			return
		}
		if _, err := w.Write(encoded[i]); err != nil {
			return
		}
	}
	for id, up := range uploads {
		f, err := os.Open(up.FilePath)
		if err != nil {
			// 文件在磁盘上已丢失：manifest 里仍有记录，导入时会报缺失
			continue
		}
		w, err := zw.Create(exportFilesDir + id)
		if err == nil {
			_, _ = io.Copy(w, f)
		}
		f.Close()
	}
}

// AdminExportGame 导出比赛：比赛设置、分组、题目列表以及用到的题库题目和文件
func AdminExportGame(c *gin.Context) {
	game := c.MustGet("game").(models.Game)

	var groups []models.GameGroup
	var gameChallenges []models.GameChallenge
	if err := dbtool.DB().Where("game_id = ?", game.GameID).Order("display_order, group_id").Find(&groups).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "ExportFailed"})})
		return
	}
	if err := dbtool.DB().Preload("Challenge").Where("game_id = ?", game.GameID).Order("ingame_id").Find(&gameChallenges).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "ExportFailed"})})
		return
	}

	// 只导出管理员发布的公告，一二三血、新题目、新提示等通知由比赛过程自动产生，不导出
	var notices []models.Notice
	if err := dbtool.DB().Where("game_id = ? AND notice_category = ?", game.GameID, models.NoticeNewAnnounce).Order("create_time, notice_id").Find(&notices).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "ExportFailed"})})
		return
	}

	manifest := &exportManifest{Type: exportTypeGame}
	fileIDs := gameFileIDs(&game)
	for _, gc := range gameChallenges {
		ch := gc.Challenge
		manifest.Challenges = append(manifest.Challenges, ch)
		fileIDs = append(fileIDs, challengeFileIDs(&ch)...)
	}
	manifest.Game = &exportGame{Game: game, Groups: groups, Challenges: gameChallenges, Notices: notices}

	writeExportArchive(c, fmt.Sprintf("%s.zip", game.Name), manifest, fileIDs)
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
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "ExportFailed"})})
		return
	}

	manifest := &exportManifest{Type: exportTypeChallenges, Challenges: challenges}
	fileIDs := make([]string, 0)
	for i := range challenges {
		fileIDs = append(fileIDs, challengeFileIDs(&challenges[i])...)
	}
	name := "challenges.zip"
	if len(challenges) == 1 {
		name = challenges[0].Name + ".zip"
	}
	writeExportArchive(c, name, manifest, fileIDs)
}

// importArchive 解析导入包，把引用到的文件写入磁盘，返回 manifest 和旧 file_id -> 新 Upload 的映射。
// 出错时已写入的文件会被删除。
func importArchive(zr *zip.Reader, userID string) (*exportManifest, map[string]models.Upload, error) {
	var manifest *exportManifest
	entries := map[string]*zip.File{}
	var challengeFiles, gameChallengeFiles []*zip.File
	var noticesFile *zip.File
	for _, zf := range zr.File {
		name := strings.ReplaceAll(zf.Name, "\\", "/")
		switch {
		case name == exportManifestName:
			manifest = &exportManifest{}
			if err := readArchiveJSON(zf, manifest); err != nil {
				return nil, nil, err
			}
		case name == exportNoticesName:
			noticesFile = zf
		case strings.HasPrefix(name, exportChallengesDir) && path.Ext(name) == ".json":
			challengeFiles = append(challengeFiles, zf)
		case strings.HasPrefix(name, exportGameChallengesDir) && path.Ext(name) == ".json":
			gameChallengeFiles = append(gameChallengeFiles, zf)
		case strings.HasPrefix(name, exportFilesDir):
			entries[strings.TrimPrefix(name, exportFilesDir)] = zf
		}
	}
	if manifest == nil || manifest.Format != exportFormat || manifest.Version > exportVersion ||
		(manifest.Type != exportTypeGame && manifest.Type != exportTypeChallenges) ||
		(manifest.Type == exportTypeGame && manifest.Game == nil) {
		return nil, nil, errImportInvalid
	}
	if err := mergeSplitFiles(manifest, challengeFiles, gameChallengeFiles, noticesFile); err != nil {
		return nil, nil, err
	}

	if err := os.MkdirAll(poolUploadDir, 0755); err != nil {
		return nil, nil, err
	}

	uploads := map[string]models.Upload{}
	cleanup := func() {
		for _, up := range uploads {
			os.Remove(up.FilePath)
		}
	}
	total := int64(0)
	for oldID, info := range manifest.Files {
		zf, ok := entries[oldID]
		if !ok {
			cleanup()
			return nil, nil, errImportInvalid
		}
		rc, err := zf.Open()
		if err != nil {
			cleanup()
			return nil, nil, err
		}
		newID := uuid.NewString()
		savedPath := filepath.Join(poolUploadDir, newID)
		out, err := os.Create(savedPath)
		if err != nil {
			rc.Close()
			cleanup()
			return nil, nil, err
		}
		hasher := sha256.New()
		// 不信任 zip 头部中的大小，实际读取时再限制
		n, err := io.Copy(io.MultiWriter(out, hasher), io.LimitReader(rc, importMaxFileSize+1))
		rc.Close()
		out.Close()
		total += n
		uploads[oldID] = models.Upload{
			FileID:     newID,
			UserID:     userID,
			FileName:   filepath.Base(info.FileName),
			FilePath:   savedPath,
			FileHash:   hex.EncodeToString(hasher.Sum(nil)),
			FileType:   info.FileType,
			FileSize:   n,
			UploadTime: time.Now().UTC(),
		}
		if err != nil || n > importMaxFileSize || total > importMaxTotalSize {
			cleanup()
			if err == nil {
				err = errImportInvalid
			}
			return nil, nil, err
		}
	}
	return manifest, uploads, nil
}

// readArchiveJSON 读取导出包中的一个 JSON 文件
func readArchiveJSON(zf *zip.File, v any) error {
	rc, err := zf.Open()
	if err != nil {
		return err
	}
	raw, err := io.ReadAll(io.LimitReader(rc, importMaxManifest+1))
	rc.Close()
	if err != nil || len(raw) > importMaxManifest {
		return errImportInvalid
	}
	if err := sonic.Unmarshal(raw, v); err != nil {
		return errImportInvalid
	}
	return nil
}

// mergeSplitFiles 把 version 2 中单独存放的题目、比赛题目和公告读回 manifest
func mergeSplitFiles(manifest *exportManifest, challengeFiles, gameChallengeFiles []*zip.File, noticesFile *zip.File) error {
	for _, zf := range challengeFiles {
		var ch models.Challenge
		if err := readArchiveJSON(zf, &ch); err != nil {
			return err
		}
		manifest.Challenges = append(manifest.Challenges, ch)
	}
	if manifest.Game == nil {
		return nil
	}
	for _, zf := range gameChallengeFiles {
		var gc models.GameChallenge
		if err := readArchiveJSON(zf, &gc); err != nil {
			return err
		}
		manifest.Game.Challenges = append(manifest.Game.Challenges, gc)
	}
	if noticesFile != nil {
		var notices []models.Notice
		if err := readArchiveJSON(noticesFile, &notices); err != nil {
			return err
		}
		manifest.Game.Notices = append(manifest.Game.Notices, notices...)
	}
	// 按原题目 id 排序，导入顺序和导出时一致
	sort.SliceStable(manifest.Challenges, func(i, j int) bool {
		return challengeIDValue(manifest.Challenges[i].ChallengeID) < challengeIDValue(manifest.Challenges[j].ChallengeID)
	})
	sort.SliceStable(manifest.Game.Challenges, func(i, j int) bool {
		return manifest.Game.Challenges[i].IngameID < manifest.Game.Challenges[j].IngameID
	})
	return nil
}

func challengeIDValue(id *int64) int64 {
	if id == nil {
		return 0
	}
	return *id
}

func remapFileID(id string, uploads map[string]models.Upload) (string, bool) {
	up, ok := uploads[id]
	return up.FileID, ok
}

func remapDownloadURL(u *string, uploads map[string]models.Upload) *string {
	id := downloadURLFileID(u)
	if id == "" {
		return u
	}
	newID, ok := remapFileID(id, uploads)
	if !ok {
		return nil
	}
	v := fileDownloadPrefix + newID
	return &v
}

// prepareImportedChallenge 替换文件引用并校验题目配置，返回已翻译的错误信息
func prepareImportedChallenge(c *gin.Context, ch *models.Challenge, uploads map[string]models.Upload) string {
	ch.ChallengeID = nil
	ch.CreateTime = time.Now().UTC()
	ch.UpdatedAt = time.Time{}
	for i := range ch.Attachments {
		a := &ch.Attachments[i]
		a.DownloadHash = nil
		if a.AttachType == models.AttachmentTypeStaticFile && a.AttachHash != nil && *a.AttachHash != "" {
			newID, ok := remapFileID(*a.AttachHash, uploads)
			if !ok {
				return i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "ImportArchiveInvalid"})
			}
			a.AttachHash = &newID
		}
		for j := range a.Pool {
			newID, ok := remapFileID(a.Pool[j].FileID, uploads)
			if !ok {
				return i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "ImportArchiveInvalid"})
			}
			a.Pool[j].FileID = newID
		}
	}
	if ch.ContainerConfig != nil {
		if err := k8stool.ValidContainerConfig(*ch.ContainerConfig); err != nil {
			return err.Error()
		}
	}
	if err := attachmentpool.Validate(ch); err != nil {
		return i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: err.Error()})
	}
	if msg := validateJudgeScript(c, ch.JudgeConfig, ch.FlagType); msg != "" {
		return ch.Name + ": " + msg
	}
	return ""
}

// AdminImport 导入题目或比赛（multipart 字段 file）
func AdminImport(c *gin.Context) {
	user := c.MustGet("user").(models.User)

	fh, err := c.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "ImportArchiveInvalid"})})
		return
	}
	f, err := fh.Open()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "ImportArchiveInvalid"})})
		return
	}
	defer f.Close()
	zr, err := zip.NewReader(f, fh.Size)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "ImportArchiveInvalid"})})
		return
	}

	manifest, uploads, err := importArchive(zr, user.UserID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "ImportArchiveInvalid"})})
		return
	}
	removeFiles := func() {
		for _, up := range uploads {
			os.Remove(up.FilePath)
		}
	}

	// 旧题目 id -> 题目，导出时的 id 只用于比赛题目关联
	oldIDs := make([]int64, len(manifest.Challenges))
	for i := range manifest.Challenges {
		ch := &manifest.Challenges[i]
		if ch.ChallengeID != nil {
			oldIDs[i] = *ch.ChallengeID
		}
		if msg := prepareImportedChallenge(c, ch, uploads); msg != "" {
			removeFiles()
			c.JSON(http.StatusBadRequest, gin.H{"code": 400, "message": msg})
			return
		}
	}

	var createdGame *models.Game
	gameChallengeCount, noticeCount := 0, 0
	err = dbtool.DB().Transaction(func(tx *gorm.DB) error {
		if len(uploads) > 0 {
			rows := make([]models.Upload, 0, len(uploads))
			for _, up := range uploads {
				rows = append(rows, up)
			}
			if err := tx.Create(&rows).Error; err != nil {
				return err
			}
		}

		idMap := map[int64]int64{}
		for i := range manifest.Challenges {
			ch := &manifest.Challenges[i]
			if err := tx.Omit(clause.Associations).Create(ch).Error; err != nil {
				return err
			}
			idMap[oldIDs[i]] = *ch.ChallengeID
		}

		if manifest.Type != exportTypeGame {
			return nil
		}
		game := manifest.Game.Game
		game.Name = CopiedGamePrefix + game.Name
		game.Visible = false
		game.Poster = remapDownloadURL(game.Poster, uploads)
		game.GameIconLight = remapDownloadURL(game.GameIconLight, uploads)
		game.GameIconDark = remapDownloadURL(game.GameIconDark, uploads)
		challenges := make([]models.GameChallenge, 0, len(manifest.Game.Challenges))
		for _, gc := range manifest.Game.Challenges {
			newID, ok := idMap[gc.ChallengeID]
			if !ok {
				return errImportInvalid
			}
			gc.ChallengeID = newID
			challenges = append(challenges, gc)
		}
		created, err := createCopiedGame(tx, game, manifest.Game.Groups, challenges)
		if err != nil {
			return err
		}
		for _, n := range manifest.Game.Notices {
			n.NoticeID = 0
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
		createdGame = &created
		gameChallengeCount = len(challenges)
		noticeCount = len(manifest.Game.Notices)
		return nil
	})
	if err != nil {
		removeFiles()
		message := i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "ImportFailed"})
		if errors.Is(err, errImportInvalid) {
			message = i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "ImportArchiveInvalid"})
		}
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": message})
		return
	}

	data := gin.H{
		"type":            manifest.Type,
		"challenge_count": len(manifest.Challenges),
	}
	if createdGame != nil {
		data["game_id"] = createdGame.GameID
		data["game_name"] = createdGame.Name
		data["game_challenge_count"] = gameChallengeCount
		data["notice_count"] = noticeCount
	}
	c.JSON(http.StatusOK, gin.H{"code": 200, "data": data})
}
