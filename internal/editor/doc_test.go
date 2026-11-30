package editor

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"compare/internal/textio"
)

func load(t *testing.T, content string) (*Doc, string) {
	t.Helper()
	p := filepath.Join(t.TempDir(), "f.txt")
	if err := os.WriteFile(p, []byte(content), 0o640); err != nil {
		t.Fatal(err)
	}
	f, err := textio.Load(p)
	if err != nil {
		t.Fatal(err)
	}
	return New(f), p
}

func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestSplitText(t *testing.T) {
	if got := SplitText(""); got != nil {
		t.Errorf("empty: %q", got)
	}
	if got := SplitText("a\n\nb\n"); strings.Join(got, "|") != "a||b|" || len(got) != 4 {
		t.Errorf("got %q", got)
	}
}

func TestUneditedRoundTrip(t *testing.T) {
	for _, content := range []string{"", "a", "a\n", "a\r\nb\nc\r", "\n\n"} {
		d, p := load(t, content)
		if d.Dirty() {
			t.Errorf("%q: dirty after load", content)
		}
		// The editor sends back lines joined with "\n".
		d.SetText(strings.Join(d.Lines(), "\n"))
		if d.Dirty() {
			t.Errorf("%q: dirty after a no-op edit", content)
		}
		if err := d.Save(""); err != nil {
			t.Fatal(err)
		}
		if got := read(t, p); got != content {
			t.Errorf("%q: saved %q", content, got)
		}
	}
}

func TestEditKeepsLineEndings(t *testing.T) {
	tests := []struct {
		name, in, text, want string
	}{
		{"CRLF file, new line", "a\r\nb\r\n", "a\nX\nb", "a\r\nX\r\nb\r\n"},
		{"no final newline kept", "a\nb", "a\nb\nc", "a\nb\nc"},
		{"mixed: unchanged lines keep theirs", "a\r\nb\nc\r\nd\n", "a\nb\nNEW\nd", "a\r\nb\nNEW\nd\n"},
		{"mixed: dominant for new lines", "a\r\nb\r\nc\n", "a\nb\nc\nd", "a\r\nb\r\nc\nd\r\n"},
		{"CR file", "a\rb\r", "a\nb\nc", "a\rb\rc\r"},
		{"emptied", "a\nb\n", "", ""},
		{"empty file gets LF", "", "x", "x\n"},
	}
	for _, tt := range tests {
		d, p := load(t, tt.in)
		d.SetText(tt.text)
		if !d.Dirty() {
			t.Errorf("%s: not dirty", tt.name)
		}
		if err := d.Save(""); err != nil {
			t.Fatal(err)
		}
		if got := read(t, p); got != tt.want {
			t.Errorf("%s: saved %q, want %q", tt.name, got, tt.want)
		}
		if d.Dirty() {
			t.Errorf("%s: dirty after save", tt.name)
		}
	}
}

func TestConvert(t *testing.T) {
	d, p := load(t, "a\r\nb\nc")
	if err := d.SetLineEnding(textio.LF); err != nil {
		t.Fatal(err)
	}
	if eol, mixed := d.LineEnding(); eol != textio.LF || mixed || !d.Dirty() {
		t.Errorf("after LF: %v %v dirty=%v", eol, mixed, d.Dirty())
	}
	if err := d.SetEncoding(textio.UTF16LE, true); err != nil {
		t.Fatal(err)
	}
	if err := d.Save(""); err != nil {
		t.Fatal(err)
	}
	want := "\xff\xfea\x00\n\x00b\x00\n\x00c\x00"
	if got := read(t, p); got != want {
		t.Errorf("saved %q, want %q", got, want)
	}
	// Reloaded, it's the same document.
	f, _ := textio.Load(p)
	if f.Encoding != textio.UTF16LE || !f.BOM || strings.Join(f.Lines, "|") != "a|b|c" {
		t.Errorf("reloaded %+v", f)
	}
	// A converted-back line ending with no content change is not dirty.
	d.SetLineEnding(textio.LF)
	if d.Dirty() {
		t.Error("forcing the line ending it already has made it dirty")
	}

	if err := d.SetEncoding(textio.Windows1252, true); err == nil {
		t.Error("Windows-1252 with a BOM accepted")
	}
	if err := d.SetEncoding(textio.Encoding(99), false); err == nil {
		t.Error("unknown encoding accepted")
	}
	if err := d.SetLineEnding(textio.EOLNone); err == nil {
		t.Error("EOLNone accepted as a line ending")
	}
}

func TestSaveUnrepresentable(t *testing.T) {
	d, p := load(t, "caf\xe9\n") // Windows-1252
	d.SetText("emoji 😀")
	if err := d.Save(""); err == nil {
		t.Fatal("saved an emoji as Windows-1252")
	}
	if got := read(t, p); got != "caf\xe9\n" {
		t.Errorf("failed save changed the file: %q", got)
	}
	if !d.Dirty() {
		t.Error("failed save cleared dirty")
	}
	entries, _ := os.ReadDir(filepath.Dir(p))
	if len(entries) != 1 {
		t.Errorf("leftover files: %v", entries)
	}
}

func TestSaveAsAndPermissions(t *testing.T) {
	d, p := load(t, "a\n")
	d.SetText("b")
	other := filepath.Join(filepath.Dir(p), "g.txt")
	if err := d.Save(other); err != nil {
		t.Fatal(err)
	}
	if d.Path() != other || read(t, other) != "b\n" || read(t, p) != "a\n" {
		t.Errorf("save as: path %s, other %q, orig %q", d.Path(), read(t, other), read(t, p))
	}
	if runtime.GOOS == "windows" {
		return
	}
	// Saving over an existing file keeps its mode; through a symlink keeps
	// the link.
	_, p2 := load(t, "x\n")
	link := filepath.Join(filepath.Dir(p2), "link.txt")
	if err := os.Symlink(p2, link); err != nil {
		t.Fatal(err)
	}
	f, _ := textio.Load(link)
	d2 := New(f)
	d2.SetText("y")
	if err := d2.Save(""); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Lstat(link); fi.Mode()&os.ModeSymlink == 0 {
		t.Error("symlink replaced by a file")
	}
	if fi, _ := os.Stat(p2); fi.Mode().Perm() != 0o640 || read(t, p2) != "y\n" {
		t.Errorf("target: mode %v, %q", fi.Mode().Perm(), read(t, p2))
	}
}

func TestReplace(t *testing.T) {
	d, _ := load(t, "a\n")
	d.SetText("changed")
	d.SetEncoding(textio.UTF16BE, false)
	f, _ := textio.Decode([]byte("fresh\n"), textio.Options{})
	d.Replace(f)
	if d.Dirty() || d.Lines()[0] != "fresh" {
		t.Errorf("after Replace: dirty=%v %q", d.Dirty(), d.Lines())
	}
}
