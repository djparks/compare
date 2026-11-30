package settings

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"

	"compare/internal/rules"
)

func TestDefaultsWhenMissing(t *testing.T) {
	s := Open(filepath.Join(t.TempDir(), "gocompare"))
	got, err := s.Settings()
	if err != nil || !reflect.DeepEqual(got, Defaults()) {
		t.Errorf("Settings() = %+v, %v; want defaults", got, err)
	}
	if list, err := s.Recent(); err != nil || len(list) != 0 {
		t.Errorf("Recent() = %v, %v; want empty", list, err)
	}
}

func TestSaveAndLoad(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "gocompare")
	s := Open(dir)
	want := Defaults()
	want.Theme = "dark"
	want.FontSize = 15
	want.Algorithm = "myers"
	want.Compare.IgnoreCase = true
	saved, err := s.SaveSettings(want)
	if err != nil || !reflect.DeepEqual(saved, want) {
		t.Fatalf("SaveSettings = %+v, %v", saved, err)
	}
	got, err := Open(dir).Settings() // a fresh store reads the file
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("reloaded %+v, %v; want %+v", got, err, want)
	}
	// No temporary files left behind.
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 || entries[0].Name() != "settings.json" {
		t.Errorf("dir contains %v", entries)
	}
}

func TestInvalidValuesAreNormalized(t *testing.T) {
	s := Open(t.TempDir())
	saved, err := s.SaveSettings(Settings{Theme: "neon", FontSize: 500, Algorithm: "magic", Intraline: "line", TabWidth: 0, Fallback: "EBCDIC", LineDetails: true, ContextLines: -1, DetectMoves: true, Syntax: true})
	if err != nil {
		t.Fatal(err)
	}
	if want := Defaults(); !reflect.DeepEqual(saved, want) {
		t.Errorf("saved %+v, want defaults %+v", saved, want)
	}
}

func TestCorruptSettingsFile(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "settings.json"), []byte("{not json"), 0o644)
	got, err := Open(dir).Settings()
	if err == nil {
		t.Error("no error for corrupt file")
	}
	if !reflect.DeepEqual(got, Defaults()) {
		t.Errorf("got %+v, want defaults alongside the error", got)
	}
}

// Fields missing from an older or partial file keep their defaults.
func TestPartialFile(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"theme":"light"}`), 0o644)
	got, err := Open(dir).Settings()
	if err != nil || got.Theme != "light" || got.FontSize != Defaults().FontSize || got.Algorithm != "histogram" {
		t.Errorf("got %+v, %v", got, err)
	}
}

func TestRecent(t *testing.T) {
	s := Open(t.TempDir())
	t0 := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	add := func(left string, i int) {
		if err := s.AddRecent(Recent{Kind: Text, Left: left, Right: left + "2", When: t0.Add(time.Duration(i) * time.Minute)}); err != nil {
			t.Fatal(err)
		}
	}
	add("a", 0)
	add("b", 1)
	add("a", 2) // re-adding moves it to the top instead of duplicating

	list, err := s.Recent()
	if err != nil || len(list) != 2 || list[0].Left != "a" || list[1].Left != "b" || !list[0].When.Equal(t0.Add(2*time.Minute)) {
		t.Fatalf("Recent() = %+v, %v", list, err)
	}

	s.RemoveRecent(Text, "b", "b2")
	if list, _ = s.Recent(); len(list) != 1 || list[0].Left != "a" {
		t.Errorf("after remove: %+v", list)
	}

	for i := 0; i < MaxRecent+5; i++ {
		add(fmt.Sprint("f", i), i)
	}
	if list, _ = s.Recent(); len(list) != MaxRecent || list[0].Left != fmt.Sprint("f", MaxRecent+4) {
		t.Errorf("trimmed list has %d entries, newest %q", len(list), list[0].Left)
	}

	s.ClearRecent()
	if list, _ = s.Recent(); len(list) != 0 {
		t.Errorf("after clear: %+v", list)
	}
}

func TestRecentConcurrent(t *testing.T) {
	s := Open(t.TempDir())
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s.AddRecent(Recent{Kind: Text, Left: fmt.Sprint(i), Right: "x"})
		}(i)
	}
	wg.Wait()
	if list, err := s.Recent(); err != nil || len(list) != 20 {
		t.Errorf("got %d entries, %v; want 20 (no lost updates)", len(list), err)
	}
}

func TestViewOptions(t *testing.T) {
	s := Open(t.TempDir())
	st, _ := s.Settings()
	if !st.LineDetails || st.ContextLines != 3 || st.WordWrap || st.ShowWhitespace {
		t.Errorf("defaults: %+v", st)
	}
	st.WordWrap, st.ShowWhitespace, st.ContextLines = true, true, 500
	saved, err := s.SaveSettings(st)
	if err != nil || !saved.WordWrap || !saved.ShowWhitespace || saved.ContextLines != 3 {
		t.Errorf("saved %+v, %v", saved, err)
	}
}

func TestRulesSettings(t *testing.T) {
	s := Open(t.TempDir())
	st := Defaults()
	st.FileTypes = []rules.FileType{{Name: "Odd", Patterns: []string{"*.odd"}, Grammar: "klingon", TabWidth: 99, Encoding: "EBCDIC"}}
	saved, err := s.SaveSettings(st)
	if err != nil {
		t.Fatal(err)
	}
	ft := saved.FileTypes[0]
	if ft.Grammar != "" || ft.TabWidth != 0 || ft.Encoding != "" {
		t.Errorf("not normalized: %+v", ft)
	}
	st.IgnorePatterns = []string{`\d+`, "("}
	if _, err := s.SaveSettings(st); err == nil {
		t.Error("saved a bad ignore pattern")
	}
	// An empty list of types stays empty (the user removed them all).
	st = Defaults()
	st.FileTypes = []rules.FileType{}
	saved, _ = s.SaveSettings(st)
	if len(saved.FileTypes) != 0 {
		t.Errorf("types %v", saved.FileTypes)
	}
}
