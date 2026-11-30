package session

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"compare/internal/fsx"
	"compare/internal/rules"
)

var update = flag.Bool("update", false, "rewrite golden files in testdata")

func golden(t *testing.T, path string, got []byte) {
	t.Helper()
	if *update {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run with -update to create it)", err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s differs:\n got %s\nwant %s", path, got, want)
	}
}

func marshal(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return append(b, '\n')
}

// Schema version 0: the per-pair files from before sessions. Their
// migration is pinned by a golden file.
func TestMigrateV0Golden(t *testing.T) {
	c, _ := os.ReadFile("testdata/v0/constraints.json")
	f, _ := os.ReadFile("testdata/v0/folders.json")
	list, err := MigrateLegacy(c, f)
	if err != nil {
		t.Fatal(err)
	}
	golden(t, "testdata/v0/migrated.golden.json", marshal(t, sessionsData{Version: SchemaVersion, Sessions: list}))
	// The empty pair is dropped; the rest became auto-saved sessions.
	if len(list) != 2 || list[0].Name != "" || list[0].Text.FileType != "Go" || len(list[0].Text.Replacements) != 1 ||
		list[1].Kind != Folder || list[1].Folder.Options.Align[0] != (fsx.Pair{Left: "d/foo_v1.txt", Right: "d/foo_v2.txt"}) {
		t.Errorf("migrated %+v", list)
	}
}

// A store with only version 0 files migrates on first use and writes
// sessions.json; the old files stay.
func TestStoreMigratesOnOpen(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"constraints.json", "folders.json"} {
		b, _ := os.ReadFile("testdata/v0/" + n)
		os.WriteFile(filepath.Join(dir, n), b, 0o644)
	}
	s := Open(dir)
	c, swapped, err := s.Load("/work/b.go", "/work/a.go")
	if err != nil || !swapped || len(c.Anchors) != 1 || c.FileType != "Go" {
		t.Fatalf("Load after migration: %+v %v %v", c, swapped, err)
	}
	if _, err := os.Stat(filepath.Join(dir, sessionsFile)); err != nil {
		t.Error("sessions.json not written")
	}
	if _, err := os.Stat(filepath.Join(dir, "constraints.json")); err != nil {
		t.Error("old file removed")
	}
	x, _, ok, _ := s.Auto(Folder, "/work/L", "/work/R")
	if !ok || len(x.Folder.Options.Align) != 1 {
		t.Errorf("folder session %+v", x)
	}
}

// Schema version 1: the current format reads and writes back unchanged.
func TestV1Golden(t *testing.T) {
	b, err := os.ReadFile("testdata/v1/sessions.json")
	if err != nil {
		t.Fatal(err)
	}
	list, err := decode(b)
	if err != nil {
		t.Fatal(err)
	}
	golden(t, "testdata/v1/sessions.json", marshal(t, sessionsData{Version: SchemaVersion, Sessions: list}))
	byName := map[string]Session{}
	for _, x := range list {
		byName[x.Name] = x
	}
	if x := byName["Release check"]; x.Kind != Text || x.Group != "Work" || x.Text.Filter != "diffs" || !x.Text.Minor || len(x.Text.Isolations) != 1 {
		t.Errorf("text session %+v", x)
	}
	if x := byName["Photos backup"]; x.Kind != Sync || x.Sync.Mode != "mirror-right" || !x.Sync.Trash || x.Sync.Options.Method != fsx.Content {
		t.Errorf("sync session %+v", x)
	}
}

func TestDecodeVersions(t *testing.T) {
	if _, err := decode([]byte(`{"version": 99, "sessions": []}`)); err == nil || !strings.Contains(err.Error(), "newer") {
		t.Errorf("future version: %v", err)
	}
	if _, err := decode([]byte(`{"version": 0}`)); err == nil {
		t.Error("version 0 file accepted")
	}
	if _, err := decode([]byte(`{nope`)); err == nil {
		t.Error("corrupt file accepted")
	}
}

// A file that can't be read is never overwritten (named sessions would be
// lost).
func TestCorruptFileIsKept(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, sessionsFile)
	os.WriteFile(p, []byte("{nope"), 0o644)
	s := Open(dir)
	if _, err := s.Update("", Text, "/a", "/b", func(*Session) {}); err == nil {
		t.Error("update over a corrupt file")
	}
	if _, err := s.Named(); err == nil || !strings.Contains(err.Error(), "fix or remove") {
		t.Errorf("Named: %v", err)
	}
	if b, _ := os.ReadFile(p); string(b) != "{nope" {
		t.Error("corrupt file was overwritten")
	}
}

func TestAutoSessions(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "cfg")
	s := Open(dir)
	if c, _, err := s.Load("/l", "/r"); err != nil || !c.IsZero() {
		t.Fatalf("empty store: %+v %v", c, err)
	}
	l := lines("a,b,c")
	c := Constraints{
		Anchors:      []Anchor{{Left: RangeRef(l, 0, 0), Right: RangeRef(l, 1, 2)}},
		Isolations:   []Isolation{{Side: "right", Lines: RangeRef(l, 2, 2)}},
		Replacements: []rules.Replacement{{Left: "x", Right: "y"}},
	}
	if err := s.Save("/l", "/r", c); err != nil {
		t.Fatal(err)
	}
	got, swapped, err := Open(dir).Load("/l", "/r")
	if err != nil || swapped || !reflect.DeepEqual(got, c) {
		t.Errorf("Load = %+v %v %v", got, swapped, err)
	}
	if got, swapped, _ := s.Load("/r", "/l"); !swapped || !reflect.DeepEqual(got, c) {
		t.Errorf("swapped Load = %+v %v", got, swapped)
	}
	// Saving the swapped pair replaces it (one session per pair).
	s.Save("/r", "/l", c)
	if _, swapped, _ := s.Load("/l", "/r"); !swapped {
		t.Error("swapped save didn't replace the original")
	}
	// Other state in the session survives a constraints update.
	s.Update("", Text, "/r", "/l", func(x *Session) { x.Text.Filter = "diffs" })
	s.Save("/r", "/l", Constraints{})
	x, _, ok, _ := s.Auto(Text, "/r", "/l")
	if !ok || x.Text.Filter != "diffs" || !x.Text.Constraints.IsZero() {
		t.Errorf("session %+v", x)
	}
	// Kinds are separate.
	if _, _, ok, _ := s.Auto(Folder, "/r", "/l"); ok {
		t.Error("text session found as a folder session")
	}
	// No temporary files left.
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Errorf("dir holds %v", entries)
	}
}

func TestNamedSessions(t *testing.T) {
	s := Open(t.TempDir())
	auto, err := s.Update("", Folder, "/L", "/R", func(x *Session) {
		o := fsx.DefaultOptions()
		o.Method = fsx.Content
		x.Folder = &FolderState{Options: &o, Filter: "diffs"}
	})
	if err != nil {
		t.Fatal(err)
	}
	named, err := s.SaveAs(auto.ID, "  Nightly ", "Work")
	if err != nil || named.Name != "Nightly" || named.Group != "Work" || named.ID == auto.ID || named.Folder.Filter != "diffs" {
		t.Fatalf("SaveAs %+v %v", named, err)
	}
	// A copy: changing it leaves the auto session alone.
	s.Update(named.ID, Folder, "/L2", "/R", func(x *Session) { x.Folder.Filter = "orphans" })
	a2, _, _, _ := s.Auto(Folder, "/L", "/R")
	if a2.Folder.Filter != "diffs" {
		t.Errorf("auto changed: %+v", a2.Folder)
	}
	if _, err := s.SaveAs(auto.ID, "NIGHTLY", ""); err == nil {
		t.Error("duplicate name accepted")
	}
	if _, err := s.SaveAs(auto.ID, " ", ""); err == nil {
		t.Error("empty name accepted")
	}
	other, _ := s.Create(Text, "/a", "/b", "Alpha", "")
	list, _ := s.Named()
	if len(list) != 2 || list[0].Name != "Alpha" || list[1].Name != "Nightly" || list[1].Left != "/L2" {
		t.Errorf("Named %+v", list)
	}
	if found, err := s.FindName("nightly"); err != nil || found.ID != named.ID {
		t.Errorf("FindName %+v %v", found, err)
	}
	if found, err := s.FindName(other.ID); err != nil || found.Name != "Alpha" {
		t.Errorf("FindName by id %+v %v", found, err)
	}
	if _, err := s.Rename(other.ID, "Nightly", ""); err == nil {
		t.Error("rename to a taken name")
	}
	if r, err := s.Rename(other.ID, "Beta", "Home"); err != nil || r.Group != "Home" {
		t.Errorf("rename %+v %v", r, err)
	}
	if err := s.Delete(named.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(named.ID); err != ErrNotFound {
		t.Errorf("deleted session: %v", err)
	}
	if err := s.Delete(named.ID); err != ErrNotFound {
		t.Errorf("second delete: %v", err)
	}
	// Updating a named session that's gone fails rather than creating one.
	if _, err := s.Update(named.ID, Folder, "/L", "/R", func(*Session) {}); err != ErrNotFound {
		t.Errorf("update of deleted: %v", err)
	}
}

func TestAutoCapAndConcurrency(t *testing.T) {
	s := Open(t.TempDir())
	named, _ := s.Create(Text, "/keep", "/me", "Keep", "")
	c := Constraints{Isolations: []Isolation{{Side: "left", Lines: RangeRef([]string{"x"}, 0, 0)}}}
	var wg sync.WaitGroup
	for i := 0; i < MaxAuto+20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if err := s.Save(fmt.Sprint("/l", i), "/r", c); err != nil {
				t.Error(err)
			}
		}(i)
	}
	wg.Wait()
	s.mu.Lock()
	list, err := s.load()
	s.mu.Unlock()
	if err != nil || len(list) != MaxAuto+1 {
		t.Errorf("%d sessions stored, %v; want %d", len(list), err, MaxAuto+1)
	}
	if _, err := s.Get(named.ID); err != nil {
		t.Error("named session dropped by the cap")
	}
}
