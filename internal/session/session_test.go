package session

import (
	"strings"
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
