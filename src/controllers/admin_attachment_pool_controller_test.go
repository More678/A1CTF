package controllers

import (
	"archive/zip"
	"bytes"
	"mime/multipart"
	"net/http/httptest"
	"testing"

	"a1ctf/src/db/models"
)

func zipHeader(t *testing.T, files map[string]string) *multipart.FileHeader {
	t.Helper()
	var zbuf bytes.Buffer
	zw := zip.NewWriter(&zbuf)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(content))
	}
	zw.Close()

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("archive", "pool.zip")
	fw.Write(zbuf.Bytes())
	mw.Close()

	req := httptest.NewRequest("POST", "/", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if err := req.ParseMultipartForm(1 << 20); err != nil {
		t.Fatal(err)
	}
	return req.MultipartForm.File["archive"][0]
}

func TestReadPoolArchiveStripsDirectoriesAndReadsManifest(t *testing.T) {
	fh := zipHeader(t, map[string]string{
		"../../etc/evil.bin":  "a",
		"sub/flag{b}.bin":     "b",
		"__MACOSX/._evil.bin": "x",
		"manifest.json":       `{"evil.bin": "flag{a}"}`,
	})

	files, manifest, err := readPoolArchive(fh)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 {
		t.Fatalf("expected 2 files, got %d", len(files))
	}
	for _, f := range files {
		if f.name != "evil.bin" && f.name != "flag{b}.bin" {
			t.Fatalf("directory not stripped: %q", f.name)
		}
	}
	if manifest["evil.bin"] != "flag{a}" {
		t.Fatalf("manifest not parsed: %v", manifest)
	}
}

func TestReadPoolArchiveRejectsDuplicateNames(t *testing.T) {
	fh := zipHeader(t, map[string]string{"a/x.bin": "1", "b/x.bin": "2"})
	if _, _, err := readPoolArchive(fh); err == nil {
		t.Fatal("expected duplicate name error")
	}
}

func TestReadPoolArchiveWithoutManifest(t *testing.T) {
	fh := zipHeader(t, map[string]string{"a.bin": "1"})
	files, manifest, err := readPoolArchive(fh)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || manifest != nil {
		t.Fatalf("expected one file and nil manifest, got %d %v", len(files), manifest)
	}
}

// 只有 manifest 记录和同名文件都存在的组合才成为条目
func TestMatchPoolManifest(t *testing.T) {
	files := []poolImportFile{
		{name: "a.bin", data: []byte("a")},
		{name: "b.bin", data: []byte("b")}, // manifest 中没有
		{name: "c.bin", data: []byte("c")}, // manifest 中 flag 为空
	}
	manifest := map[string]string{
		"a.bin": " flag{a} ",
		"c.bin": "  ",
		"d.bin": "flag{d}", // 压缩包里没有文件
	}
	matched, skipped := matchPoolManifest(files, manifest)
	if len(matched) != 1 || matched[0].name != "a.bin" || matched[0].flag != "flag{a}" {
		t.Fatalf("matched = %+v", matched)
	}
	want := []string{"b.bin", "c.bin", "d.bin"}
	if len(skipped) != len(want) {
		t.Fatalf("skipped = %v", skipped)
	}
	for i := range want {
		if skipped[i] != want[i] {
			t.Fatalf("skipped = %v", skipped)
		}
	}
}

func TestPoolExportNames(t *testing.T) {
	entries := []models.AttachmentPoolEntry{
		{FileID: "id1", FileName: "a.zip"},
		{FileID: "id2", FileName: "a.zip"},          // 重名
		{FileID: "id3"},                             // 没记录原始文件名
		{FileID: "id4", FileName: "../../etc/x.bin"}, // 只取文件名
		{FileID: "id5", FileName: "manifest.json"},  // 不能覆盖 manifest
	}
	got := poolExportNames(entries, map[string]string{"id3": "attachment.tar.gz"})
	want := []string{"a.zip", "2_a.zip", "3_id3.gz", "x.bin", "5_manifest.json"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("poolExportNames = %v, want %v", got, want)
		}
	}
}
