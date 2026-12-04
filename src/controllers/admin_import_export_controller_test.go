package controllers

import (
	"os"
	"strings"
	"testing"
	"testing/fstest"

	challengepack "a1ctf/src/utils/challenge_pack"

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
	ch.POST("/pool/export", noop)
	ch.POST("/:challenge_id/pool/reassign", noop)
	ch.GET("/export", noop)
	ch.POST("/import", noop)
}

// 导入时只复制包里引用到的文件，记录原文件名和内容哈希
func TestCopyPackFiles(t *testing.T) {
	t.Chdir(t.TempDir())
	fsys := fstest.MapFS{
		"challenges/misc/a/challenge.yaml":         {Data: []byte(`name: a
category: misc
flag_type: static
judge:
  type: dynamic
attachments:
  - name: hello.txt
    type: static
    file: attachments/hello.txt
`)},
		"challenges/misc/a/attachments/hello.txt":  {Data: []byte("hello")},
		"challenges/misc/a/attachments/unused.txt": {Data: []byte("unused")},
	}
	p, err := challengepack.Read(fsys)
	if err != nil {
		t.Fatal(err)
	}
	files, err := copyPackFiles(fsys, p, "user")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 {
		t.Fatalf("copied %d files", len(files))
	}
	f := files["challenges/misc/a/attachments/hello.txt"]
	data, err := os.ReadFile(f.upload.FilePath)
	if err != nil || string(data) != "hello" || f.upload.FileName != "hello.txt" || f.upload.FileSize != 5 ||
		f.upload.FileHash != "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824" || f.upload.FileType != "text/plain; charset=utf-8" {
		t.Fatalf("stored file wrong: %+v %q %v", f.upload, data, err)
	}
	files.remove(false)
	if _, err := os.Stat(f.upload.FilePath); !os.IsNotExist(err) {
		t.Fatalf("file not removed: %v", err)
	}
}

func TestExportFileName(t *testing.T) {
	got := exportFileName(`a/b: c`)
	if !strings.HasPrefix(got, "a_b_ c-") || !strings.HasSuffix(got, ".zip") || len(got) != len("a_b_ c-20060102.zip") {
		t.Fatalf("exportFileName = %q", got)
	}
}
