package ui

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"unicode/utf16"

	"compare/internal/diff"
	"compare/internal/settings"
)

func write(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func newApp(t *testing.T, args ...string) *App {
	t.Helper()
	return New(settings.Open(filepath.Join(t.TempDir(), "config")), args, "test")
}

func TestClassify(t *testing.T) {
	dir := t.TempDir()
	f1, f2 := write(t, dir, "a.txt", "a"), write(t, dir, "b.txt", "b")
	d1, d2 := filepath.Join(dir, "d1"), filepath.Join(dir, "d2")
	os.Mkdir(d1, 0o755)
	os.Mkdir(d2, 0o755)
	a := newApp(t)
	tests := []struct {
		left, right string
		want        settings.Kind
		errPart     string
	}{
		{f1, f2, settings.Text, ""},
		{d1, d2, settings.Folder, ""},
		{f1, d1, "", "file with a folder"},
		{f1, filepath.Join(dir, "nope"), "", "right: " + filepath.Join(dir, "nope") + " doesn't exist"},
		{"", f2, "", "both"},
	}
	for _, tt := range tests {
		got, err := a.Classify(tt.left, tt.right)
		if got != tt.want || (tt.errPart == "") != (err == nil) || (err != nil && !strings.Contains(err.Error(), tt.errPart)) {
			t.Errorf("Classify(%q, %q) = %q, %v", tt.left, tt.right, got, err)
		}
	}
}

func TestInitial(t *testing.T) {
	dir := t.TempDir()
	f1, f2 := write(t, dir, "a.txt", "a"), write(t, dir, "b.txt", "b")

	if st := newApp(t).Initial(); len(st.Tabs) != 0 || st.Warning != "" || st.Version != "test" {
		t.Errorf("no args: %+v", st)
	}
	if st := newApp(t, f1).Initial(); st.HomeLeft != f1 || len(st.Tabs) != 0 {
		t.Errorf("one arg: %+v", st)
	}
	st := newApp(t, f1, f2).Initial()
	if want := []TabSpec{{Kind: settings.Text, Left: f1, Right: f2}}; !reflect.DeepEqual(st.Tabs, want) || st.Warning != "" {
		t.Errorf("two files: %+v", st)
	}
	if st := newApp(t, f1, filepath.Join(dir, "missing")).Initial(); len(st.Tabs) != 0 || !strings.Contains(st.Warning, "right") {
		t.Errorf("missing file: %+v", st)
	}
	if st := newApp(t, "a", "b", "c").Initial(); !strings.Contains(st.Warning, "at most two") {
		t.Errorf("three args: %+v", st)
	}
	// Relative paths are made absolute, since the GUI has no working dir.
	wd, _ := os.Getwd()
	os.Chdir(dir)
	defer os.Chdir(wd)
	if st := newApp(t, "a.txt").Initial(); st.HomeLeft != f1 {
		// macOS temp dirs may resolve through /private; compare by suffix.
		if !strings.HasSuffix(st.HomeLeft, filepath.Join(filepath.Base(dir), "a.txt")) {
			t.Errorf("relative path not made absolute: %q", st.HomeLeft)
		}
	}
}

func TestCompareTextView(t *testing.T) {
	dir := t.TempDir()
	left := write(t, dir, "l.txt", "Gibberish\n1\n2\n3\n4\nsame\n")
	right := write(t, dir, "r.txt", "Gibberish\n1\n2\n5\n4\nsame\nadded\n")
	a := newApp(t)
	v, err := a.CompareText(left, right, "")
	if err != nil {
		t.Fatal(err)
	}
	if v.Identical || v.Algorithm != "histogram" || v.Left.Name != "l.txt" || v.Left.Encoding != "UTF-8" || v.Left.LineEnding != "LF" || v.Right.Lines != 7 {
		t.Errorf("view header: %+v %+v", v.Left, v.Right)
	}
	wantRows := [][4]int{{0, 1, 1, 0}, {0, 2, 2, 0}, {0, 3, 3, 0}, {1, 4, 4, 0}, {0, 5, 5, 0}, {0, 6, 6, 0}, {3, 0, 7, 0}}
	if !reflect.DeepEqual(v.Rows, wantRows) {
		t.Errorf("rows = %v\nwant %v", v.Rows, wantRows)
	}
	if want := []RowSpans{{Row: 3, Left: [][2]int{{0, 1}}, Right: [][2]int{{0, 1}}}}; !reflect.DeepEqual(v.Spans, want) {
		t.Errorf("spans = %+v", v.Spans)
	}
	if want := [][3]int{{3, 4, 0}, {6, 7, 0}}; !reflect.DeepEqual(v.Hunks, want) {
		t.Errorf("hunks = %v", v.Hunks)
	}
	// The comparison was added to the recent list.
	if r := a.Recent(); len(r) != 1 || r[0].Left != left || r[0].Kind != settings.Text {
		t.Errorf("recent = %+v", r)
	}
}

// Saved settings drive the comparison: here, ignoring case makes the files
// identical, and the differing row is marked unimportant.
func TestCompareUsesSettings(t *testing.T) {
	dir := t.TempDir()
	left, right := write(t, dir, "l", "Hello\n"), write(t, dir, "r", "hello\n")
	a := newApp(t)
	st := a.Settings()
	st.Compare.IgnoreCase = true
	st.Algorithm = "myers"
	if _, err := a.SaveSettings(st); err != nil {
		t.Fatal(err)
	}
	v, err := a.CompareText(left, right, "")
	if err != nil {
		t.Fatal(err)
	}
	if !v.Identical || v.Algorithm != "myers" || v.Rows[0][3]&FlagUnimportant == 0 || len(v.Hunks) != 1 || v.Hunks[0][2] != 1 {
		t.Errorf("view = %+v", v)
	}
}

func TestCompareBinaryAndErrors(t *testing.T) {
	dir := t.TempDir()
	b1, b2 := write(t, dir, "b1", "x\x00y"), write(t, dir, "b2", "x\x00y")
	a := newApp(t)
	v, err := a.CompareText(b1, b2, "")
	if err != nil || !v.Left.Binary || !v.Identical || len(v.Rows) != 0 {
		t.Errorf("binary: %+v, %v", v, err)
	}
	if _, err := a.CompareText(b1, filepath.Join(dir, "missing"), ""); err == nil || !strings.Contains(err.Error(), "right: "+filepath.Join(dir, "missing")+" doesn't exist") {
		t.Errorf("missing file: %v", err)
	}
	if _, err := a.CompareText(dir, b1, ""); err == nil || !strings.Contains(err.Error(), "left: "+dir+" is a folder") {
		t.Errorf("folder: %v", err)
	}
}

// Spans are UTF-16 offsets: "é" is one unit (two UTF-8 bytes) and "😀" is
// two units (four UTF-8 bytes).
func TestUTF16Spans(t *testing.T) {
	text := "é😀 x"
	// The span covering "x": bytes 7..8.
	got := utf16Spans(text, []diff.Span{{Start: 0, End: 2}, {Start: 2, End: 6}, {Start: 7, End: 8}})
	want := [][2]int{{0, 1}, {1, 3}, {4, 5}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("utf16Spans = %v, want %v", got, want)
	}
	// Cross-check against encoding to UTF-16 directly.
	u := utf16.Encode([]rune(text))
	if string(utf16.Decode(u[4:5])) != "x" {
		t.Error("cross-check failed")
	}
}

func TestRecentAndSettingsMethods(t *testing.T) {
	a := newApp(t)
	if r := a.Recent(); r == nil || len(r) != 0 {
		t.Errorf("Recent() on empty store = %#v, want empty non-nil slice (JSON [])", r)
	}
	dir := t.TempDir()
	d1, d2 := filepath.Join(dir, "x"), filepath.Join(dir, "y")
	os.Mkdir(d1, 0o755)
	os.Mkdir(d2, 0o755)
	if _, err := a.OpenFolder(d1, d2, settings.Folder, ""); err != nil {
		t.Fatal(err)
	}
	if r := a.Recent(); len(r) != 1 || r[0].Kind != settings.Folder {
		t.Errorf("recent = %+v", r)
	}
	a.RemoveRecent(settings.Folder, d1, d2)
	if len(a.Recent()) != 0 {
		t.Error("RemoveRecent didn't remove")
	}
	saved, err := a.SaveSettings(settings.Settings{Theme: "dark"})
	if err != nil || saved.Theme != "dark" || saved.FontSize != settings.Defaults().FontSize {
		t.Errorf("SaveSettings = %+v, %v", saved, err)
	}
}

func TestStartDir(t *testing.T) {
	dir := t.TempDir()
	f := write(t, dir, "f.txt", "")
	for in, want := range map[string]string{"": "", dir: dir, f: dir, filepath.Join(dir, "nope.txt"): dir, "/no/such/dir/x": ""} {
		if got := startDir(in); got != want {
			t.Errorf("startDir(%q) = %q, want %q", in, got, want)
		}
	}
}
