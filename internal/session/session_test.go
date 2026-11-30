package session

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func lines(s string) []string { return strings.Split(s, ",") }

func TestResolveSurvivesEdits(t *testing.T) {
	orig := lines("package x,,func a() {,  return 1,},,func b() {,  return 1,}")
	ref := Ref(orig, 7) // the second "  return 1", in b
	tests := []struct {
		name   string
		edited []string
		want   int
		ok     bool
	}{
		{"unchanged", orig, 7, true},
		{"lines inserted above", lines("package x,import y,,func a() {,  return 1,},,func b() {,  return 1,}"), 8, true},
		{"other copy edited", lines("package x,,func a() {,  return 2,},,func b() {,  return 1,}"), 7, true},
		{"context changed, unique text", lines("package x,,func b() {,  return 1,}"), 3, true},
		{"line deleted", lines("package x,,func a() {,  return 2,},,func b() {,  return 3,}"), 0, false},
	}
	for _, tt := range tests {
		got, ok := Resolve(tt.edited, ref)
		if ok != tt.ok || (ok && got != tt.want) {
			t.Errorf("%s: Resolve = %d, %v; want %d, %v", tt.name, got, ok, tt.want, tt.ok)
		}
	}
	// A common line whose context no longer matches anywhere is ambiguous:
	// it is dropped rather than guessed.
	amb := lines("x,  return 1,y,z,  return 1,w")
	if _, ok := Resolve(amb, ref); ok {
		t.Error("ambiguous line resolved")
	}
}

func TestResolveRange(t *testing.T) {
	l := lines("a,b,c,d,e")
	r := RangeRef(l, 1, 3)
	if f, e, ok := ResolveRange(lines("z,a,b,c,d,e"), r); !ok || f != 2 || e != 4 {
		t.Errorf("shifted range = %d-%d %v", f, e, ok)
	}
	if _, _, ok := ResolveRange(lines("a,b,c,e"), r); ok {
		t.Error("range with its last line deleted resolved")
	}
}

func TestStore(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "cfg")
	s := Open(dir)
	if c, _, err := s.Load("/l", "/r"); err != nil || !c.IsZero() {
		t.Fatalf("empty store: %+v %v", c, err)
	}
	l := lines("a,b,c")
	c := Constraints{
		Anchors:    []Anchor{{Left: RangeRef(l, 0, 0), Right: RangeRef(l, 1, 2)}},
		Isolations: []Isolation{{Side: "right", Lines: RangeRef(l, 2, 2)}},
	}
	if err := s.Save("/l", "/r", c); err != nil {
		t.Fatal(err)
	}
	got, swapped, err := Open(dir).Load("/l", "/r")
	if err != nil || swapped || !reflect.DeepEqual(got, c) {
		t.Errorf("Load = %+v %v %v", got, swapped, err)
	}
	// The swapped pair finds it, flagged.
	if got, swapped, _ := s.Load("/r", "/l"); !swapped || !reflect.DeepEqual(got, c) {
		t.Errorf("swapped Load = %+v %v", got, swapped)
	}
	// Saving the swapped pair replaces it; saving nothing removes it.
	s.Save("/r", "/l", c)
	if _, swapped, _ := s.Load("/l", "/r"); !swapped {
		t.Error("swapped save didn't replace the original")
	}
	s.Save("/l", "/r", Constraints{})
	if got, _, _ := s.Load("/r", "/l"); !got.IsZero() {
		t.Errorf("not removed: %+v", got)
	}
	// No temporary files left.
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Errorf("dir holds %v", entries)
	}
}

func TestStoreCapAndConcurrency(t *testing.T) {
	s := Open(t.TempDir())
	c := Constraints{Isolations: []Isolation{{Side: "left", Lines: RangeRef([]string{"x"}, 0, 0)}}}
	var wg sync.WaitGroup
	for i := 0; i < MaxPairs+20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if err := s.Save(fmt.Sprint("/l", i), "/r", c); err != nil {
				t.Error(err)
			}
		}(i)
	}
	wg.Wait()
	pairs, err := s.read()
	if err != nil || len(pairs) != MaxPairs {
		t.Errorf("%d pairs stored, %v; want %d", len(pairs), err, MaxPairs)
	}
}

func TestFolderPairs(t *testing.T) {
	s := Open(t.TempDir())
	if got, err := s.LoadFolderPairs("/a", "/b"); err != nil || got != nil {
		t.Fatalf("empty store: %v %v", got, err)
	}
	pairs := []FolderPair{{Left: "x/foo_v1.txt", Right: "x/foo_v2.txt"}}
	if err := s.SaveFolderPairs("/a", "/b", pairs); err != nil {
		t.Fatal(err)
	}
	got, _ := s.LoadFolderPairs("/a", "/b")
	if len(got) != 1 || got[0] != pairs[0] {
		t.Errorf("load %v", got)
	}
	got, _ = s.LoadFolderPairs("/b", "/a")
	if len(got) != 1 || got[0].Left != "x/foo_v2.txt" || got[0].Right != "x/foo_v1.txt" {
		t.Errorf("swapped %v", got)
	}
	if err := s.SaveFolderPairs("/b", "/a", nil); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.LoadFolderPairs("/a", "/b"); got != nil {
		t.Errorf("after removing: %v", got)
	}
}
