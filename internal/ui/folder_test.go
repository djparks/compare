package ui

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"compare/internal/fsx"
	"compare/internal/settings"
)

func folders(t *testing.T, l, r map[string]string) (string, string) {
	t.Helper()
	root := t.TempDir()
	mk := func(dir string, spec map[string]string) {
		for p, c := range spec {
			full := filepath.Join(dir, filepath.FromSlash(p))
			if strings.HasSuffix(p, "/") {
				os.MkdirAll(full, 0o755)
				continue
			}
			os.MkdirAll(filepath.Dir(full), 0o755)
			if err := os.WriteFile(full, []byte(c), 0o644); err != nil {
				t.Fatal(err)
			}
			tm := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
			os.Chtimes(full, tm, tm)
		}
	}
	left, right := filepath.Join(root, "L"), filepath.Join(root, "R")
	os.Mkdir(left, 0o755)
	os.Mkdir(right, 0o755)
	mk(left, l)
	mk(right, r)
	return left, right
}

func rowsOf(v *FolderView) []string {
	var out []string
	for _, r := range v.Rows {
		out = append(out, strings.Repeat(" ", r.Depth)+r.Key+" "+string(r.Status))
	}
	return out
}

func openScan(t *testing.T, a *App, left, right string, o *fsx.Options) (int, *FolderView) {
	t.Helper()
	open, err := a.OpenFolder(left, right, settings.Folder, "")
	if err != nil {
		t.Fatal(err)
	}
	id := open.ID
	v, err := a.ScanFolder(id, o)
	if err != nil {
		t.Fatal(err)
	}
	return id, v
}

func TestFolderView(t *testing.T) {
	left, right := folders(t, map[string]string{"d/a.txt": "1", "d/b.txt": "2", "x.txt": "x"}, map[string]string{"d/a.txt": "1", "d/b.txt": "3", "y.txt": "y"})
	a := newApp(t)
	var mu sync.Mutex
	var events []string
	a.emit = func(name string, data any) {
		mu.Lock()
		events = append(events, name)
		mu.Unlock()
	}
	o := fsx.DefaultOptions()
	o.Method = fsx.Content
	_, v := openScan(t, a, left, right, &o)
	want := []string{"d different", " d/a.txt same", " d/b.txt different", "x.txt left-only", "y.txt right-only"}
	if got := rowsOf(v); !slices.Equal(got, want) {
		t.Errorf("rows %q", got)
	}
	if v.Rows[0].End != 3 || v.Rows[1].End != 2 || v.Rows[0].Counts == nil || v.Rows[0].Counts.Different != 1 {
		t.Errorf("tree structure %+v", v.Rows[0])
	}
	if v.Totals.Differences() != 3 || v.Status != fsx.Different {
		t.Errorf("totals %+v", v.Totals)
	}
	if r := a.Recent(); len(r) != 1 || r[0].Kind != settings.Folder {
		t.Errorf("recent %+v", r)
	}
	if _, err := a.OpenFolder(left, filepath.Join(left, "x.txt"), settings.Folder, ""); err == nil {
		t.Error("opened a folder against a file")
	}
}

func TestFolderCopyDeleteRename(t *testing.T) {
	left, right := folders(t, map[string]string{"new/a.txt": "A", "same.txt": "s", "old.txt": "o"}, map[string]string{"same.txt": "s", "gone.txt": "g"})
	a := newApp(t)
	id, _ := openScan(t, a, left, right, nil)

	plan, err := a.FolderPlan(id, PlanRequest{Op: "copy", Keys: []string{"new"}, Side: "left"})
	if err != nil || len(plan.Actions) != 1 {
		t.Fatalf("plan %+v %v", plan, err)
	}
	res, err := a.FolderApply(id, plan.Actions, fsx.ApplyOptions{PreserveTimes: true}, "Copy to right")
	if err != nil || res.Summary.Copied != 1 || res.Summary.Errors != 0 {
		t.Fatalf("apply %+v %v", res, err)
	}
	if !slices.Contains(rowsOf(res.View), " new/a.txt same") {
		t.Errorf("after copy %q", rowsOf(res.View))
	}
	if res.Log == "" {
		t.Error("no log written")
	} else if b, _ := os.ReadFile(res.Log); !strings.Contains(string(b), "1 copied") {
		t.Errorf("log:\n%s", b)
	}

	plan, _ = a.FolderPlan(id, PlanRequest{Op: "delete", Keys: []string{"gone.txt"}, Side: "right"})
	res, err = a.FolderApply(id, plan.Actions, fsx.ApplyOptions{}, "Delete")
	if err != nil || res.Summary.Deleted != 1 || slices.ContainsFunc(rowsOf(res.View), func(s string) bool { return strings.Contains(s, "gone") }) {
		t.Fatalf("delete %+v %v", res, err)
	}

	// Renaming the right's copy pairs nothing; renaming the left's old.txt
	// to same.txt is refused.
	if _, err := a.FolderRename(id, "left", "old.txt", "same.txt"); err == nil {
		t.Error("renamed over an existing file")
	}
	v, err := a.FolderRename(id, "left", "old.txt", "renamed.txt")
	if err != nil {
		t.Fatal(err)
	}
	if got := rowsOf(v); !slices.Contains(got, "renamed.txt left-only") || slices.Contains(got, "old.txt left-only") {
		t.Errorf("after rename %q", got)
	}
	v, err = a.FolderMakeDir(id, "right", "", "renamed.txt")
	if err != nil {
		t.Fatal(err)
	}
	// A folder doesn't pair with a file of the same name.
	if got := rowsOf(v); !slices.Contains(got, "renamed.txt left-only") || !slices.Contains(got, "renamed.txt~2 right-only") {
		t.Errorf("after make folder %q", got)
	}
}

func TestFolderApplyRejectsOutsidePaths(t *testing.T) {
	left, right := folders(t, map[string]string{"a": "1"}, map[string]string{})
	a := newApp(t)
	id, _ := openScan(t, a, left, right, nil)
	outside := filepath.Join(t.TempDir(), "victim")
	os.WriteFile(outside, []byte("x"), 0o644)
	bad := []fsx.Action{{Kind: fsx.DeleteAction, Side: fsx.Right, Dst: outside}}
	if _, err := a.FolderApply(id, bad, fsx.ApplyOptions{}, "x"); err == nil {
		t.Fatal("deleted outside the compared folders")
	}
	if _, err := os.Stat(outside); err != nil {
		t.Fatal("file outside was touched")
	}
	bad = []fsx.Action{{Kind: fsx.DeleteAction, Side: fsx.Right, Dst: right}}
	if _, err := a.FolderApply(id, bad, fsx.ApplyOptions{}, "x"); err == nil {
		t.Fatal("deleted the compared folder itself")
	}
}

func TestFolderAlignPersists(t *testing.T) {
	left, right := folders(t, map[string]string{"d/foo_v1.txt": "x"}, map[string]string{"d/foo_v2.txt": "x"})
	a := newApp(t)
	id, _ := openScan(t, a, left, right, nil)
	v, err := a.FolderAlign(id, "d/foo_v1.txt", "d/foo_v2.txt")
	if err != nil {
		t.Fatal(err)
	}
	if got := rowsOf(v); !slices.Equal(got, []string{"d same", " d/foo_v1.txt same"}) || !v.Rows[1].Aligned {
		t.Errorf("aligned %q", got)
	}
	a.CloseFolder(id)

	// Reopened (and swapped): the pair is remembered.
	id2, v2 := openScan(t, a, right, left, nil)
	if len(v2.Rows) != 2 || !v2.Rows[1].Aligned || v2.Rows[1].Left.Name != "foo_v2.txt" {
		t.Fatalf("reopened %q", rowsOf(v2))
	}
	v2, err = a.FolderUnalign(id2, v2.Rows[1].Key)
	if err != nil || len(v2.Rows) != 3 {
		t.Fatalf("unaligned %q %v", rowsOf(v2), err)
	}
	if _, err := a.FolderAlign(id2, "d", "d/foo_v1.txt"); err == nil {
		t.Error("aligned a folder with a file")
	}
}

func TestFolderSyncPlanAndTouch(t *testing.T) {
	left, right := folders(t, map[string]string{"a.txt": "new", "b.txt": "same"}, map[string]string{"a.txt": "old", "b.txt": "same", "c.txt": "extra"})
	os.Chtimes(filepath.Join(left, "a.txt"), time.Now(), time.Now())
	a := newApp(t)
	id, _ := openScan(t, a, left, right, nil)
	plan, err := a.FolderPlan(id, PlanRequest{Op: "sync", Mode: "mirror-right"})
	if err != nil || len(plan.Actions) != 2 {
		t.Fatalf("plan %+v %v", plan, err)
	}
	if _, err := a.FolderPlan(id, PlanRequest{Op: "sync", Mode: "sideways"}); err == nil {
		t.Error("accepted an unknown mode")
	}
	v, err := a.FolderTouch(id, "right", []string{"a.txt"}, "other")
	if err != nil {
		t.Fatal(err)
	}
	// Quick compare: sizes equal and now the times too.
	if got := rowsOf(v); !slices.Contains(got, "a.txt same") {
		t.Errorf("after touch %q", got)
	}
}

func TestFolderCancel(t *testing.T) {
	left, right := folders(t, map[string]string{"a": "1"}, map[string]string{"a": "1"})
	a := newApp(t)
	open, err := a.OpenFolder(left, right, settings.Sync, "")
	if err != nil {
		t.Fatal(err)
	}
	id := open.ID
	a.CancelFolder(id) // nothing running: harmless
	if _, err := a.ScanFolder(id, nil); err != nil {
		t.Fatal(err)
	}
	if r := a.Recent(); r[0].Kind != settings.Sync {
		t.Errorf("recent kind %s", r[0].Kind)
	}
	a.CloseFolder(id)
	if _, err := a.ScanFolder(id, nil); err == nil {
		t.Error("scanned a closed comparison")
	}
}
