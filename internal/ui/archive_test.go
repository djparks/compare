package ui

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"compare/internal/fsx"
	"compare/internal/settings"
)

func zipOf(t *testing.T, p string, files map[string]string) {
	t.Helper()
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for name, body := range files {
		w, _ := zw.CreateHeader(&zip.FileHeader{Name: name, Modified: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)})
		w.Write([]byte(body))
	}
	zw.Close()
	f.Close()
}

func TestArchiveFolderCompare(t *testing.T) {
	left, right := folders(t, map[string]string{"a.txt": "1", "b.txt": "2", "only.txt": "o"}, map[string]string{})
	z := filepath.Join(filepath.Dir(right), "R.zip")
	zipOf(t, z, map[string]string{"a.txt": "1", "b.txt": "changed", "c/in.txt": "x"})
	a := newApp(t)
	if k, err := a.Classify(left, z); err != nil || k != settings.Folder {
		t.Fatalf("Classify folder+zip = %v %v", k, err)
	}
	if k, _ := a.Classify(z, z); k != settings.Folder {
		t.Errorf("Classify zip+zip = %v", k)
	}
	open, err := a.OpenFolder(left, z, settings.Folder, "")
	if err != nil {
		t.Fatal(err)
	}
	o := fsx.DefaultOptions()
	o.Method = fsx.Content
	v, err := a.ScanFolder(open.ID, &o)
	if err != nil {
		t.Fatal(err)
	}
	got := rowsOf(v)
	for _, want := range []string{"a.txt same", "b.txt different", "only.txt left-only", "c right-only"} {
		found := false
		for _, g := range got {
			found = found || strings.TrimSpace(g) == want
		}
		if !found {
			t.Errorf("missing %q in %q", want, got)
		}
	}
	if !v.ReadOnly[1] || v.ReadOnly[0] || v.Roots[1] == z || v.Right != z {
		t.Errorf("readOnly %v roots %v right %q", v.ReadOnly, v.Roots, v.Right)
	}
	tmp := v.Roots[1]
	// Nothing may be written to the archive side.
	if _, err := a.FolderPlan(open.ID, PlanRequest{Op: "copy", Keys: []string{"only.txt"}, Side: "left"}); err == nil || !strings.Contains(err.Error(), "archive") {
		t.Errorf("copy into the archive: %v", err)
	}
	if _, err := a.FolderPlan(open.ID, PlanRequest{Op: "delete", Keys: []string{"b.txt"}, Side: "right"}); err == nil {
		t.Error("delete in the archive allowed")
	}
	if _, err := a.FolderPlan(open.ID, PlanRequest{Op: "sync", Mode: "mirror-right"}); err == nil {
		t.Error("sync into the archive allowed")
	}
	if _, err := a.FolderRename(open.ID, "right", "b.txt", "x.txt"); err == nil {
		t.Error("rename in the archive allowed")
	}
	// Copying out of it is fine.
	plan, err := a.FolderPlan(open.ID, PlanRequest{Op: "copy", Keys: []string{"c"}, Side: "right"})
	if err != nil || len(plan.Actions) != 1 {
		t.Fatalf("copy out: %+v %v", plan, err)
	}
	if _, err := a.FolderApply(open.ID, plan.Actions, fsx.ApplyOptions{}, "Copy"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(left, "c", "in.txt")); string(b) != "x" {
		t.Errorf("copied %q", b)
	}
	a.CloseFolder(open.ID)
	if _, err := os.Stat(tmp); !os.IsNotExist(err) {
		t.Errorf("temporary folder left: %v", err)
	}
}
