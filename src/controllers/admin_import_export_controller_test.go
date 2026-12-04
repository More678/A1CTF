package controllers

import (
	"a1ctf/src/db/models"
	"archive/zip"
	"bytes"
	"os"
	"testing"

	"github.com/gin-gonic/gin"
)

func noop(*gin.Context) {}

// 新增的静态路由与已有的参数路由在同一层，gin 注册冲突时会 panic
func TestImportExportRoutesDoNotConflict(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	game := r.Group("/api/admin/game")
	game.POST("/list", noop)
	game.POST("/create", noop)
	game.GET("/:game_id", noop)
	game.PUT("/:game_id", noop)
	game.DELETE("/:game_id", noop)
	game.POST("/:game_id/copy", noop)
	game.GET("/:game_id/export", noop)
	game.POST("/import", noop)
	game.POST("/:game_id/challenge/:challenge_id", noop)

	ch := r.Group("/api/admin/challenge")
	ch.POST("/list", noop)
	ch.POST("/create", noop)
	ch.GET("/:challenge_id", noop)
	ch.PUT("/:challenge_id", noop)
	ch.DELETE("/:challenge_id", noop)
	ch.POST("/pool/import", noop)
	ch.POST("/:challenge_id/pool/reassign", noop)
	ch.GET("/export", noop)
	ch.POST("/import", noop)
}

func TestExportFileIDs(t *testing.T) {
	poster := "/api/file/download/0b8f6a9e-3c39-4a3e-9d3c-111111111111"
	remote := "https://example.com/poster.png"
	g := models.Game{Poster: &poster, GameIconLight: &remote}
	if ids := gameFileIDs(&g); len(ids) != 1 || ids[0] != "0b8f6a9e-3c39-4a3e-9d3c-111111111111" {
		t.Fatalf("gameFileIDs = %v", ids)
	}

	hash := "file-a"
	ch := models.Challenge{Attachments: models.AttachmentConfigs{
		{AttachType: models.AttachmentTypeStaticFile, AttachHash: &hash},
		{AttachType: models.AttachmentTypeRemoteFile, AttachHash: &hash},
		{AttachType: models.AttachmentTypeAttachmentPool, Pool: []models.AttachmentPoolEntry{{FileID: "p1", Flag: "f1"}, {FileID: "p2", Flag: "f2"}}},
	}}
	ids := challengeFileIDs(&ch)
	if len(ids) != 3 || ids[0] != "file-a" || ids[1] != "p1" || ids[2] != "p2" {
		t.Fatalf("challengeFileIDs = %v", ids)
	}

	uploads := map[string]models.Upload{"0b8f6a9e-3c39-4a3e-9d3c-111111111111": {FileID: "0b8f6a9e-3c39-4a3e-9d3c-222222222222"}}
	if got := remapDownloadURL(&poster, uploads); got == nil || *got != "/api/file/download/0b8f6a9e-3c39-4a3e-9d3c-222222222222" {
		t.Fatalf("remapDownloadURL = %v", got)
	}
	if got := remapDownloadURL(&remote, uploads); got != &remote {
		t.Fatalf("external url should be kept")
	}
}

func buildArchive(t *testing.T, manifest string, files map[string]string) *zip.Reader {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create(exportManifestName)
	w.Write([]byte(manifest))
	for name, content := range files {
		w, _ := zw.Create(exportFilesDir + name)
		w.Write([]byte(content))
	}
	zw.Close()
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	return zr
}

func TestImportArchive(t *testing.T) {
	t.Chdir(t.TempDir())

	manifest := `{"format":"a1ctf-export","version":1,"type":"challenges","challenges":[],"files":{"old-1":{"file_name":"a.txt","file_type":"text/plain"}}}`
	m, uploads, err := importArchive(buildArchive(t, manifest, map[string]string{"old-1": "hello"}), "user")
	if err != nil {
		t.Fatal(err)
	}
	if m.Type != exportTypeChallenges || len(uploads) != 1 {
		t.Fatalf("unexpected result: %+v %v", m, uploads)
	}
	up := uploads["old-1"]
	data, err := os.ReadFile(up.FilePath)
	if err != nil || string(data) != "hello" || up.FileSize != 5 || up.FileName != "a.txt" || up.FileID == "old-1" {
		t.Fatalf("stored file wrong: %+v %q %v", up, data, err)
	}

	// 缺少 manifest 中声明的文件
	if _, _, err := importArchive(buildArchive(t, manifest, nil), "user"); err == nil {
		t.Fatal("expected error for missing file")
	}
	// 格式不对
	if _, _, err := importArchive(buildArchive(t, `{"format":"other","version":1,"type":"challenges"}`, nil), "user"); err == nil {
		t.Fatal("expected error for wrong format")
	}
	// 比赛包缺少 game
	if _, _, err := importArchive(buildArchive(t, `{"format":"a1ctf-export","version":1,"type":"game"}`, nil), "user"); err == nil {
		t.Fatal("expected error for game archive without game")
	}
}
