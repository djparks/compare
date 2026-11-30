package fsx

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

var archTime = time.Date(2026, 3, 4, 5, 6, 0, 0, time.UTC)

func makeZip(t *testing.T, p string, files map[string]string) {
	t.Helper()
	f, _ := os.Create(p)
	zw := zip.NewWriter(f)
	for name, body := range files {
		h := &zip.FileHeader{Name: name, Method: zip.Deflate, Modified: archTime}
		if name[len(name)-1] == '/' {
			h.SetMode(os.ModeDir | 0o755)
		}
		w, err := zw.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(body))
	}
	zw.Close()
	f.Close()
}

func makeTgz(t *testing.T, p string, files map[string]string, link string) {
	t.Helper()
	f, _ := os.Create(p)
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	for name, body := range files {
		tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(body)), ModTime: archTime, Typeflag: tar.TypeReg})
		tw.Write([]byte(body))
	}
	if link != "" {
		tw.WriteHeader(&tar.Header{Name: link, Linkname: "/etc/passwd", Typeflag: tar.TypeSymlink, ModTime: archTime})
	}
	tw.Close()
	gz.Close()
	f.Close()
}

func TestExtractZip(t *testing.T) {
	dir := t.TempDir()
	z := filepath.Join(dir, "a.zip")
	makeZip(t, z, map[string]string{"top.txt": "x", "sub/": "", "sub/in.txt": "yy", "../evil.txt": "no", "/abs.txt": "no"})
	out := filepath.Join(dir, "out")
	os.Mkdir(out, 0o755)
	if err := ExtractArchive(context.Background(), z, out); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(out, "sub", "in.txt")); string(b) != "yy" {
		t.Errorf("in.txt = %q", b)
	}
	if fi, err := os.Stat(filepath.Join(out, "top.txt")); err != nil || !fi.ModTime().Equal(archTime) {
		t.Errorf("time not kept: %v %v", fi, err)
	}
	for _, bad := range []string{filepath.Join(dir, "evil.txt"), filepath.Join(out, "abs.txt"), "/abs.txt"} {
		if _, err := os.Stat(bad); err == nil {
			t.Errorf("%s was written", bad)
		}
	}
}

func TestExtractTarAndCompare(t *testing.T) {
	dir := t.TempDir()
	tgz := filepath.Join(dir, "a.tar.gz")
	makeTgz(t, tgz, map[string]string{"pkg/a.txt": "same", "pkg/b.txt": "old"}, "pkg/link")
	out := filepath.Join(dir, "out")
	os.Mkdir(out, 0o755)
	if err := ExtractArchive(context.Background(), tgz, out); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(out, "pkg", "link")); err == nil {
		t.Error("link was extracted")
	}
	// Compared with a folder like it.
	folder := filepath.Join(dir, "folder")
	os.MkdirAll(filepath.Join(folder, "pkg"), 0o755)
	os.WriteFile(filepath.Join(folder, "pkg", "a.txt"), []byte("same"), 0o644)
	os.WriteFile(filepath.Join(folder, "pkg", "b.txt"), []byte("new"), 0o644)
	res, err := Compare(context.Background(), out, folder, Options{Method: Content, CaseNames: "off"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Find("pkg/a.txt").Status != Same || res.Find("pkg/b.txt").Status != Different {
		t.Errorf("statuses %v", statuses(res))
	}
}

func TestArchiveKinds(t *testing.T) {
	for name, want := range map[string]bool{"a.zip": true, "A.JAR": true, "x.tar": true, "x.tar.gz": true, "x.tgz": true, "x.tar.bz2": true, "x.txt": false, "x.gz": false} {
		if IsArchive(name) != want {
			t.Errorf("IsArchive(%q) = %v", name, !want)
		}
	}
	if err := ExtractArchive(context.Background(), "x.txt", t.TempDir()); err == nil {
		t.Error("not an archive: no error")
	}
}

func TestExtractCancel(t *testing.T) {
	dir := t.TempDir()
	z := filepath.Join(dir, "a.zip")
	makeZip(t, z, map[string]string{"a": "1"})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := ExtractArchive(ctx, z, t.TempDir()); !errors.Is(err, context.Canceled) {
		t.Errorf("err %v", err)
	}
}

func TestExtractLimits(t *testing.T) {
	dir := t.TempDir()
	z := filepath.Join(dir, "a.zip")
	makeZip(t, z, map[string]string{"a": "0123456789", "b": "0123456789"})
	defer func(f int, b int64) { MaxArchiveFiles, MaxArchiveBytes = f, b }(MaxArchiveFiles, MaxArchiveBytes)
	MaxArchiveBytes = 15
	if err := ExtractArchive(context.Background(), z, t.TempDir()); !errors.Is(err, errTooBig) {
		t.Errorf("bytes: %v", err)
	}
	MaxArchiveBytes, MaxArchiveFiles = 1<<20, 1
	if err := ExtractArchive(context.Background(), z, t.TempDir()); !errors.Is(err, errTooBig) {
		t.Errorf("files: %v", err)
	}
}
