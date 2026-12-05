package controllers

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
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

	"a1ctf/src/db/models"
	"a1ctf/src/tasks"
	attachmentpool "a1ctf/src/utils/attachment_pool"
	dbtool "a1ctf/src/utils/db_tool"
	i18ntool "a1ctf/src/utils/i18n_tool"
	"a1ctf/src/utils/ristretto_tool"
)

const (
	poolMaxFileSize    = 50 * 1024 * 1024  // 单个池文件上限
	poolMaxTotalSize   = 500 * 1024 * 1024 // 单次导入解压后总大小上限
	poolMaxFileCount   = 1000              // 单次导入文件数上限
	poolManifestName   = "manifest.json"
	poolUploadDir      = "./data/uploads/files"
	poolStoredBaseName = "attachment"
)

var errPoolImportTooLarge = errors.New("AttachmentPoolImportTooLarge")

// AttachmentPoolImportEntry 导入结果，file_name 仅用于管理端展示原始文件名
type AttachmentPoolImportEntry struct {
	FileID   string `json:"file_id"`
	Flag     string `json:"flag"`
	FileName string `json:"file_name"`
}

// AttachmentPoolAssignment 管理端查看的分配结果
type AttachmentPoolAssignment struct {
	GameID     int64   `json:"game_id"`
	GameName   string  `json:"game_name"`
	TeamID     int64   `json:"team_id"`
	TeamName   string  `json:"team_name"`
	Flag       string  `json:"flag"`
	EntryIndex int     `json:"entry_index"` // -1 表示条目已被删除
	FileID     *string `json:"file_id"`
	Solved     bool    `json:"solved"`
}

func parseChallengeIDParam(c *gin.Context) (int64, bool) {
	challengeID, err := strconv.ParseInt(c.Param("challenge_id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "InvalidChallengeID"}),
		})
		return 0, false
	}
	return challengeID, true
}

func loadPoolChallenge(c *gin.Context, challengeID int64) (*models.Challenge, *models.AttachmentConfig, bool) {
	var challenge models.Challenge
	if err := dbtool.DB().Where("challenge_id = ?", challengeID).First(&challenge).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{
				"code":    404,
				"message": i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "ChallengeNotFound"}),
			})
		} else {
			c.JSON(http.StatusInternalServerError, gin.H{
				"code":    500,
				"message": i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "SystemError"}),
			})
		}
		return nil, nil, false
	}

	pool := attachmentpool.FindPool(challenge.Attachments)
	if challenge.FlagType != models.FlagTypeAttachmentPool || pool == nil || len(pool.Pool) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "ChallengeNotAttachmentPool"}),
		})
		return nil, nil, false
	}
	return &challenge, pool, true
}

// AdminReassignAttachmentPool 按当前附件池为所有未解出的队伍重新分配（原地更新 team_flags）
func AdminReassignAttachmentPool(c *gin.Context) {
	challengeID, ok := parseChallengeIDParam(c)
	if !ok {
		return
	}
	_, pool, ok := loadPoolChallenge(c, challengeID)
	if !ok {
		return
	}

	var changed int
	var gameIDs []int64
	err := dbtool.DB().Transaction(func(tx *gorm.DB) error {
		var err error
		changed, gameIDs, err = attachmentpool.ReassignUnsolved(tx, challengeID, pool.Pool)
		return err
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "SystemError"}),
		})
		return
	}

	for _, gameID := range gameIDs {
		ristretto_tool.InvalidateTeamFlags(gameID, challengeID)
	}

	challengeIDStr := strconv.FormatInt(challengeID, 10)
	tasks.LogAdminOperation(c, models.ActionUpdate, models.ResourceTypeChallenge, &challengeIDStr, map[string]interface{}{
		"operation":     "reassign_attachment_pool",
		"changed_teams": changed,
	})

	c.JSON(http.StatusOK, gin.H{
		"code": 200,
		"data": gin.H{
			"changed_teams": changed,
		},
	})
}

// AdminGetAttachmentPoolAssignments 查看每个队伍分配到的附件池条目；带 game_id 时只看这场比赛，否则看所有比赛
func AdminGetAttachmentPoolAssignments(c *gin.Context) {
	challengeID, ok := parseChallengeIDParam(c)
	if !ok {
		return
	}
	_, pool, ok := loadPoolChallenge(c, challengeID)
	if !ok {
		return
	}

	type row struct {
		GameID      int64
		GameName    string
		TeamID      int64
		TeamName    string
		FlagContent string
		Solved      bool
	}
	var gameID int64
	if v := c.Query("game_id"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{
				"code":    400,
				"message": i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "InvalidRequestPayload"}),
			})
			return
		}
		gameID = id
	}
	query := dbtool.DB().Model(&models.TeamFlag{}).Where("team_flags.challenge_id = ?", challengeID)
	if gameID != 0 {
		query = query.Where("team_flags.game_id = ?", gameID)
	}
	var rows []row
	if err := query.
		Select(`team_flags.game_id, games.name AS game_name, team_flags.team_id, teams.team_name, team_flags.flag_content,
			EXISTS (SELECT 1 FROM solves s WHERE s.game_id = team_flags.game_id AND s.challenge_id = team_flags.challenge_id AND s.team_id = team_flags.team_id AND s.solve_status = ?) AS solved`, models.SolveCorrect).
		Joins("JOIN teams ON teams.team_id = team_flags.team_id").
		Joins("JOIN games ON games.game_id = team_flags.game_id").
		Order("team_flags.game_id, team_flags.team_id").
		Scan(&rows).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "SystemError"}),
		})
		return
	}

	result := make([]AttachmentPoolAssignment, 0, len(rows))
	for _, r := range rows {
		idx := attachmentpool.EntryIndexForFlag(pool.Pool, r.FlagContent)
		item := AttachmentPoolAssignment{
			GameID:     r.GameID,
			GameName:   r.GameName,
			TeamID:     r.TeamID,
			TeamName:   r.TeamName,
			Flag:       r.FlagContent,
			EntryIndex: idx,
			Solved:     r.Solved,
		}
		if idx >= 0 {
			fileID := pool.Pool[idx].FileID
			item.FileID = &fileID
		}
		result = append(result, item)
	}

	c.JSON(http.StatusOK, gin.H{
		"code": 200,
		"data": result,
	})
}

type poolImportFile struct {
	name string // 原始文件名（不含目录）
	flag string
	data []byte
}

// matchPoolManifest 只保留 manifest 中有记录且压缩包里有同名文件的组合；
// 没有 manifest 记录的文件、flag 为空的记录、找不到文件的记录都会跳过，返回跳过的名字。
func matchPoolManifest(files []poolImportFile, manifest map[string]string) ([]poolImportFile, []string) {
	matched := make([]poolImportFile, 0, len(files))
	skipped := make([]string, 0)
	present := map[string]struct{}{}
	for _, f := range files {
		present[f.name] = struct{}{}
		flag := strings.TrimSpace(manifest[f.name])
		if flag == "" {
			skipped = append(skipped, f.name)
			continue
		}
		f.flag = flag
		matched = append(matched, f)
	}
	for name := range manifest {
		if _, ok := present[name]; !ok {
			skipped = append(skipped, name)
		}
	}
	sort.Strings(skipped)
	return matched, skipped
}

// AdminImportAttachmentPool 导入附件池文件。
//   - 字段 archive：一个 zip，必须带 manifest.json（{"文件名": "flag"}）。只有 manifest 记录和同名文件都存在的组合才会成为条目，
//     缺任意一边的都跳过，跳过的名字通过 skipped 返回
//   - 字段 files：多个原始文件，每个文件是一个条目，flag 取文件名去掉扩展名
//
// 文件以中性文件名保存，避免下载响应头泄露 flag。
// 仅保存文件并返回条目，题目配置由管理员在表单中确认后保存。
func AdminImportAttachmentPool(c *gin.Context) {
	user := c.MustGet("user").(models.User)

	form, err := c.MultipartForm()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "NoFileUploaded"}),
		})
		return
	}

	files := make([]poolImportFile, 0)
	skipped := make([]string, 0)
	totalSize := int64(0)

	for _, fh := range form.File["archive"] {
		archiveFiles, archiveManifest, err := readPoolArchive(fh)
		if err != nil {
			messageID := "AttachmentPoolInvalidArchive"
			if errors.Is(err, errPoolImportTooLarge) {
				messageID = errPoolImportTooLarge.Error()
			}
			c.JSON(http.StatusBadRequest, gin.H{
				"code":    400,
				"message": i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: messageID}),
			})
			return
		}
		if archiveManifest == nil {
			c.JSON(http.StatusBadRequest, gin.H{
				"code":    400,
				"message": i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "AttachmentPoolManifestMissing"}),
			})
			return
		}
		matched, archiveSkipped := matchPoolManifest(archiveFiles, archiveManifest)
		skipped = append(skipped, archiveSkipped...)
		for _, f := range matched {
			totalSize += int64(len(f.data))
		}
		files = append(files, matched...)
	}

	for _, fh := range form.File["files"] {
		if fh.Size > poolMaxFileSize {
			c.JSON(http.StatusBadRequest, gin.H{
				"code":    400,
				"message": i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "FileTooLarge"}),
			})
			return
		}
		data, err := readMultipartFile(fh, poolMaxFileSize)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{
				"code":    400,
				"message": i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "NoFileUploaded"}),
			})
			return
		}
		totalSize += int64(len(data))
		name := filepath.Base(fh.Filename)
		files = append(files, poolImportFile{name: name, flag: strings.TrimSuffix(name, filepath.Ext(name)), data: data})
	}

	if len(files) == 0 {
		messageID := "NoFileUploaded"
		if len(form.File["archive"]) > 0 {
			messageID = "AttachmentPoolNoMatchedEntries"
		}
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: messageID}),
		})
		return
	}
	if len(files) > poolMaxFileCount || totalSize > poolMaxTotalSize {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: errPoolImportTooLarge.Error()}),
		})
		return
	}

	if err := os.MkdirAll(poolUploadDir, 0755); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "FailedToCreateUploadDirectory"}),
		})
		return
	}

	entries := make([]AttachmentPoolImportEntry, 0, len(files))
	uploads := make([]models.Upload, 0, len(files))
	savedPaths := make([]string, 0, len(files))
	cleanup := func() {
		for _, p := range savedPaths {
			os.Remove(p)
		}
	}

	for _, f := range files {
		flag := strings.TrimSpace(f.flag)
		if flag == "" {
			cleanup()
			c.JSON(http.StatusBadRequest, gin.H{
				"code":    400,
				"message": i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "AttachmentPoolInvalidEntry"}),
			})
			return
		}

		fileID := uuid.NewString()
		savedPath := filepath.Join(poolUploadDir, fileID)
		if err := os.WriteFile(savedPath, f.data, 0644); err != nil {
			cleanup()
			c.JSON(http.StatusInternalServerError, gin.H{
				"code":    500,
				"message": i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "FailedToSaveFile"}),
			})
			return
		}
		savedPaths = append(savedPaths, savedPath)

		uploads = append(uploads, models.Upload{
			FileID:     fileID,
			UserID:     user.UserID,
			FileName:   poolStoredBaseName + filepath.Ext(f.name),
			FilePath:   savedPath,
			FileType:   "application/octet-stream",
			FileSize:   int64(len(f.data)),
			UploadTime: time.Now().UTC(),
		})
		entries = append(entries, AttachmentPoolImportEntry{FileID: fileID, Flag: flag, FileName: f.name})
	}

	if err := dbtool.DB().Create(&uploads).Error; err != nil {
		cleanup()
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "FailedToSaveFileRecord"}),
		})
		return
	}

	tasks.LogAdminOperation(c, models.ActionUpload, models.ResourceTypeFile, nil, map[string]interface{}{
		"operation":  "import_attachment_pool",
		"file_count": len(entries),
		"skipped":    skipped,
	})

	c.JSON(http.StatusOK, gin.H{
		"code":    200,
		"data":    entries,
		"skipped": skipped,
	})
}

// AdminExportAttachmentPoolPayload 要打包下载的条目，直接取表单里的条目（可能还没保存）
type AdminExportAttachmentPoolPayload struct {
	Entries []models.AttachmentPoolEntry `json:"entries" binding:"required,min=1"`
}

// poolExportNames 按条目决定 zip 里的文件名：优先用原始文件名，没有记录时用 "序号_file_id扩展名"；
// 重名时加序号前缀，保证每个条目一个文件，manifest 才能一一对应。
func poolExportNames(entries []models.AttachmentPoolEntry, storedNames map[string]string) []string {
	names := make([]string, len(entries))
	used := map[string]struct{}{poolManifestName: {}}
	for i, e := range entries {
		name := path.Base(strings.ReplaceAll(strings.TrimSpace(e.FileName), "\\", "/"))
		if name == "" || name == "." || name == "/" || strings.HasPrefix(name, ".") {
			name = fmt.Sprintf("%d_%s%s", i+1, e.FileID, filepath.Ext(storedNames[e.FileID]))
		}
		if _, dup := used[name]; dup {
			name = fmt.Sprintf("%d_%s", i+1, name)
		}
		used[name] = struct{}{}
		names[i] = name
	}
	return names
}

// AdminExportAttachmentPool 把附件池条目打包成 zip：文件用原始文件名，附带 manifest.json（{"文件名": "flag"}），
// 格式和导入一致，下载后可以直接再导入。
func AdminExportAttachmentPool(c *gin.Context) {
	var payload AdminExportAttachmentPoolPayload
	if err := c.ShouldBindJSON(&payload); err != nil || len(payload.Entries) > poolMaxFileCount {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "AttachmentPoolInvalidEntry"}),
		})
		return
	}

	ids := make([]string, 0, len(payload.Entries))
	for _, e := range payload.Entries {
		ids = append(ids, e.FileID)
	}
	var rows []models.Upload
	if err := dbtool.DB().Where("file_id IN ?", ids).Find(&rows).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "SystemError"}),
		})
		return
	}
	uploads := make(map[string]models.Upload, len(rows))
	storedNames := make(map[string]string, len(rows))
	for _, r := range rows {
		uploads[r.FileID] = r
		storedNames[r.FileID] = r.FileName
	}
	for _, e := range payload.Entries {
		if _, ok := uploads[e.FileID]; !ok {
			c.JSON(http.StatusNotFound, gin.H{
				"code":    404,
				"message": i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "FileNotFound"}),
			})
			return
		}
	}

	// 先确认文件都在上传目录里且存在，开始写 zip 之后就没法再返回错误了
	uploadDirAbs, _ := filepath.Abs("./data/uploads")
	paths := make([]string, len(payload.Entries))
	for i, e := range payload.Entries {
		abs, err := filepath.Abs(uploads[e.FileID].FilePath)
		if err == nil && strings.HasPrefix(abs, uploadDirAbs+string(filepath.Separator)) {
			if _, statErr := os.Stat(abs); statErr == nil {
				paths[i] = abs
				continue
			}
		}
		c.JSON(http.StatusNotFound, gin.H{
			"code":    404,
			"message": i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "FileNotFoundOnServer"}),
		})
		return
	}

	names := poolExportNames(payload.Entries, storedNames)
	manifest := make(map[string]string, len(names))
	for i, e := range payload.Entries {
		manifest[names[i]] = e.Flag
	}
	manifestBytes, err := sonic.ConfigStd.MarshalIndent(manifest, "", "  ")
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": i18ntool.Translate(c, &i18n.LocalizeConfig{MessageID: "SystemError"}),
		})
		return
	}

	c.Header("Content-Type", "application/zip")
	c.Header("Content-Disposition", `attachment; filename="attachment_pool.zip"`)
	c.Status(http.StatusOK)

	zw := zip.NewWriter(c.Writer)
	defer zw.Close()
	if w, err := zw.Create(poolManifestName); err == nil {
		_, _ = w.Write(manifestBytes)
	}
	for i := range payload.Entries {
		f, err := os.Open(paths[i])
		if err != nil {
			continue
		}
		if w, err := zw.Create(names[i]); err == nil {
			_, _ = io.Copy(w, f)
		}
		f.Close()
	}
}

func readMultipartFile(fh *multipart.FileHeader, limit int64) ([]byte, error) {
	f, err := fh.Open()
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, limit+1))
}

// readPoolArchive 解压 zip。只取文件名（忽略目录，防止 zip slip），并限制单文件大小、总大小和文件数（防止 zip 炸弹）。
func readPoolArchive(fh *multipart.FileHeader) ([]poolImportFile, map[string]string, error) {
	raw, err := readMultipartFile(fh, poolMaxTotalSize)
	if err != nil {
		return nil, nil, err
	}
	if len(raw) > poolMaxTotalSize {
		return nil, nil, errPoolImportTooLarge
	}

	reader, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return nil, nil, err
	}

	files := make([]poolImportFile, 0)
	var manifest map[string]string // 压缩包里没有 manifest.json 时为 nil
	seen := map[string]struct{}{}
	total := int64(0)

	for _, zf := range reader.File {
		if zf.FileInfo().IsDir() {
			continue
		}
		name := path.Base(strings.ReplaceAll(zf.Name, "\\", "/"))
		// 忽略隐藏文件和 macOS 元数据
		if name == "" || name == "." || strings.HasPrefix(name, ".") || strings.HasPrefix(zf.Name, "__MACOSX/") {
			continue
		}
		if len(files) >= poolMaxFileCount {
			return nil, nil, errPoolImportTooLarge
		}
		if zf.UncompressedSize64 > poolMaxFileSize {
			return nil, nil, errPoolImportTooLarge
		}

		rc, err := zf.Open()
		if err != nil {
			return nil, nil, err
		}
		// 不信任头部中的大小，实际读取时再限制
		data, err := io.ReadAll(io.LimitReader(rc, poolMaxFileSize+1))
		rc.Close()
		if err != nil {
			return nil, nil, err
		}
		if len(data) > poolMaxFileSize {
			return nil, nil, errPoolImportTooLarge
		}
		total += int64(len(data))
		if total > poolMaxTotalSize {
			return nil, nil, errPoolImportTooLarge
		}

		if name == poolManifestName {
			if manifest != nil {
				return nil, nil, fmt.Errorf("duplicate manifest in archive")
			}
			manifest = map[string]string{}
			if err := sonic.Unmarshal(data, &manifest); err != nil {
				return nil, nil, fmt.Errorf("invalid manifest: %w", err)
			}
			continue
		}

		if _, dup := seen[name]; dup {
			return nil, nil, fmt.Errorf("duplicate file name in archive: %s", name)
		}
		seen[name] = struct{}{}
		files = append(files, poolImportFile{name: name, data: data})
	}

	return files, manifest, nil
}
