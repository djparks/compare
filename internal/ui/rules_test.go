package ui

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"compare/internal/convert"
	"compare/internal/rules"
	"compare/internal/settings"
)

func rowKinds(d *DiffData) []string {
	var out []string
	for _, r := range d.Rows {
		s := []string{"same", "changed", "left-only", "right-only"}[r[0]]
		if r[3]&FlagUnimportant != 0 {
			s += "~"
		}
		if r[3]&FlagMoved != 0 {
			s += ">"
		}
		out = append(out, s)
	}
	return out
}

func TestFileTypeRules(t *testing.T) {
	dir := t.TempDir()
	l := write(t, dir, "a.go", "x := 1 // old\ny := 2\n")
	r := write(t, dir, "b.go", "x := 1 // new\ny := 2\n")
	a := newApp(t)
	v, err := a.CompareText(l, r, "")
	if err != nil {
		t.Fatal(err)
	}
	if v.FileType != "Go" || v.FileTypeChosen || !slices.Equal(rowKinds(&v.DiffData), []string{"same~", "same"}) {
		t.Fatalf("auto Go: %s %v", v.FileType, rowKinds(&v.DiffData))
	}
	// Choosing "Everything Else" by hand makes the comment a real change,
	// and the choice is remembered for the pair.
	ee := rules.EverythingElse
	d, err := a.Rediff(v.ID, TextEdit{FileType: &ee})
	if err != nil || d.FileType != ee || !d.FileTypeChosen || rowKinds(d)[0] != "changed" {
		t.Fatalf("everything else: %+v %v", d, err)
	}
	a.CloseText(v.ID)
	v2, _ := a.CompareText(l, r, "")
	if v2.FileType != ee {
		t.Errorf("chosen type not remembered: %s", v2.FileType)
	}
	bad := "Klingon"
	if _, err := a.Rediff(v2.ID, TextEdit{FileType: &bad}); err == nil {
		t.Error("accepted an unknown type")
	}
}

func TestReplacementsAndIgnorePatterns(t *testing.T) {
	dir := t.TempDir()
	l := write(t, dir, "a.txt", "call oldName()\nat 10:00:01\n")
	r := write(t, dir, "b.txt", "call newName()\nat 23:59:59\n")
	a := newApp(t)
	st := settings.Defaults()
	st.IgnorePatterns = []string{`\d\d:\d\d:\d\d`}
	if _, err := a.SaveSettings(st); err != nil {
		t.Fatal(err)
	}
	v, _ := a.CompareText(l, r, "")
	if got := rowKinds(&v.DiffData); !slices.Equal(got, []string{"changed", "same~"}) {
		t.Fatalf("ignore pattern: %v", got)
	}
	reps := []rules.Replacement{{Left: "oldName", Right: "newName"}}
	d, err := a.Rediff(v.ID, TextEdit{Replacements: &reps})
	if err != nil || !slices.Equal(rowKinds(d), []string{"same~", "same~"}) || len(d.Replacements) != 1 {
		t.Fatalf("replacement: %v %v", rowKinds(d), err)
	}
	badReps := []rules.Replacement{{Left: "(", Right: "x", Regex: true}}
	if _, err := a.Rediff(v.ID, TextEdit{Replacements: &badReps}); err == nil {
		t.Error("accepted a bad regex")
	}
	a.CloseText(v.ID)
	// Remembered, and swapped back when the pair is opened the other way.
	v2, _ := a.CompareText(r, l, "")
	if len(v2.Replacements) != 1 || v2.Replacements[0].Left != "newName" {
		t.Errorf("swapped replacements: %+v", v2.Replacements)
	}
}

func TestMovesInView(t *testing.T) {
	dir := t.TempDir()
	// The longer block stays in place; the shorter one moves.
	l := write(t, dir, "a.txt", "header\nmoved block line one\nmoved block line two\nstays one\nstays two\nstays three\nfooter\n")
	r := write(t, dir, "b.txt", "header\nstays one\nstays two\nstays three\nmoved block line one\nmoved block line two\nfooter\n")
	a := newApp(t)
	v, _ := a.CompareText(l, r, "")
	if len(v.Moves) != 1 || v.Moves[0] != [3]int{2, 5, 2} {
		t.Fatalf("moves %v (rows %v)", v.Moves, rowKinds(&v.DiffData))
	}
	n := 0
	for _, k := range rowKinds(&v.DiffData) {
		if strings.HasSuffix(k, ">") {
			n++
		}
	}
	if n != 4 {
		t.Errorf("moved rows %v", rowKinds(&v.DiffData))
	}
	st := settings.Defaults()
	st.DetectMoves = false
	a.SaveSettings(st)
	d, _ := a.Rediff(v.ID, TextEdit{})
	if len(d.Moves) != 0 {
		t.Errorf("moves with detection off: %v", d.Moves)
	}
}

func TestConverter(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses sh")
	}
	dir := t.TempDir()
	l := write(t, dir, "a.up", "hello\n")
	r := write(t, dir, "b.up", "HELLO\n")
	a := newApp(t)
	st := settings.Defaults()
	st.Converters = []convert.Converter{{Name: "upper", Patterns: []string{"*.up"}, Command: `sh -c 'tr a-z A-Z < "$0"' {file}`}}
	a.SaveSettings(st)
	v, err := a.CompareText(l, r, "")
	if err != nil {
		t.Fatal(err)
	}
	if !v.Identical || v.Left.Converter != "upper" || v.Left.Size != 6 {
		t.Fatalf("converted: identical %v, info %+v", v.Identical, v.Left)
	}
	if _, err := a.SaveText(v.ID, "left", ""); err == nil || !strings.Contains(err.Error(), "converter") {
		t.Errorf("saved over the original: %v", err)
	}
	if b, _ := os.ReadFile(l); string(b) != "hello\n" {
		t.Errorf("original changed: %q", b)
	}
	// Save As writes the text and turns the side into a plain file.
	out := filepath.Join(dir, "a.txt")
	res, err := a.SaveText(v.ID, "left", out)
	if err != nil || res.Info.Converter != "" {
		t.Fatalf("save as: %+v %v", res, err)
	}
	if b, _ := os.ReadFile(out); string(b) != "HELLO\n" {
		t.Errorf("saved %q", b)
	}
}

func TestBinaryCompare(t *testing.T) {
	dir := t.TempDir()
	l := filepath.Join(dir, "a.bin")
	r := filepath.Join(dir, "b.bin")
	os.WriteFile(l, []byte{0, 1, 2, 3, 4, 5, 6, 7}, 0o644)
	os.WriteFile(r, []byte{0, 1, 9, 9, 4, 5, 6, 7, 8, 9}, 0o644)
	a := newApp(t)
	v, err := a.BinaryCompare(l, r)
	if err != nil {
		t.Fatal(err)
	}
	if v.Identical || v.DiffBytes != 4 || len(v.Ranges) != 2 || v.Ranges[0] != [2]int64{2, 4} || v.Ranges[1] != [2]int64{8, 10} {
		t.Errorf("view %+v", v)
	}
	v, _ = a.BinaryCompare(l, l)
	if !v.Identical || len(v.Ranges) != 0 || len(v.LeftData) != 8 {
		t.Errorf("same file %+v", v)
	}
	if _, err := a.BinaryCompare(l, filepath.Join(dir, "nope")); err == nil {
		t.Error("missing file")
	}
}
