package ui

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

func str(s string) *string { return &s }

func TestEditSaveCycle(t *testing.T) {
	dir := t.TempDir()
	left := write(t, dir, "l.txt", "a\r\nb\r\nc\r\n")
	right := write(t, dir, "r.txt", "a\nB\nc\n")
	a := newApp(t)
	v, err := a.CompareText(left, right, "")
	if err != nil {
		t.Fatal(err)
	}
	if v.ID == 0 || v.LeftDirty || v.RightDirty {
		t.Fatalf("new view: id %d dirty %v/%v", v.ID, v.LeftDirty, v.RightDirty)
	}

	// Copy the right's middle line to the left, as the frontend would after
	// a "copy to left": only the left text is sent.
	d, err := a.Rediff(v.ID, TextEdit{Left: str("a\nB\nc")})
	if err != nil {
		t.Fatal(err)
	}
	if !d.LeftDirty || d.RightDirty {
		t.Errorf("dirty = %v/%v", d.LeftDirty, d.RightDirty)
	}
	// Still different: CRLF vs LF takes part in comparing.
	if d.Identical {
		t.Error("CRLF and LF files reported identical")
	}

	res, err := a.SaveText(v.ID, "left", "")
	if err != nil {
		t.Fatal(err)
	}
	if res.Dirty || res.Info.LineEnding != "CRLF" || res.Info.Lines != 3 {
		t.Errorf("after save: %+v", res)
	}
	if b, _ := os.ReadFile(left); string(b) != "a\r\nB\r\nc\r\n" {
		t.Errorf("saved %q", b)
	}

	// Converting the left to LF makes the sides identical.
	fc, err := a.SetFormat(v.ID, "left", "", false, "LF")
	if err != nil {
		t.Fatal(err)
	}
	if !fc.Dirty || !fc.Diff.Identical || fc.Info.LineEnding != "LF" {
		t.Errorf("after LF: %+v identical=%v", fc.SaveResult, fc.Diff.Identical)
	}
	fc, err = a.SetFormat(v.ID, "left", "UTF-16LE", true, "")
	if err != nil || fc.Info.Encoding != "UTF-16LE" || !fc.Info.BOM {
		t.Fatalf("UTF-16: %+v %v", fc, err)
	}

	// Save as switches the side to the new file.
	other := filepath.Join(dir, "l2.txt")
	res, err = a.SaveText(v.ID, "left", other)
	if err != nil || res.Info.Path != other || res.Info.Name != "l2.txt" {
		t.Fatalf("save as: %+v %v", res, err)
	}
	if b, _ := os.ReadFile(other); string(b) != "\xff\xfea\x00\n\x00B\x00\n\x00c\x00\n\x00" {
		t.Errorf("save as wrote %q", b)
	}
	if r := a.Recent(); r[0].Left != other {
		t.Errorf("recent after save as: %+v", r[0])
	}

	// Errors: bad side, bad format, closed comparison.
	if _, err := a.SaveText(v.ID, "middle", ""); err == nil {
		t.Error("bad side accepted")
	}
	if _, err := a.SetFormat(v.ID, "left", "EBCDIC", false, ""); err == nil {
		t.Error("bad encoding accepted")
	}
	if _, err := a.SetFormat(v.ID, "left", "Windows-1252", true, ""); err == nil {
		t.Error("Windows-1252 BOM accepted")
	}
	if _, err := a.SetFormat(v.ID, "left", "", false, "NEL"); err == nil {
		t.Error("bad line ending accepted")
	}
	a.CloseText(v.ID)
	if _, err := a.Rediff(v.ID, TextEdit{}); err == nil || !strings.Contains(err.Error(), "no longer open") {
		t.Errorf("closed: %v", err)
	}
}

func TestRediffSettingsAndUnsaved(t *testing.T) {
	dir := t.TempDir()
	left, right := write(t, dir, "l", "Hello\n"), write(t, dir, "r", "hello\n")
	a := newApp(t)
	v, err := a.CompareText(left, right, "")
	if err != nil || v.Identical {
		t.Fatalf("%+v %v", v, err)
	}
	// A settings change is picked up by a re-diff without reloading.
	st := a.Settings()
	st.Compare.IgnoreCase = true
	a.SaveSettings(st)
	d, err := a.Rediff(v.ID, TextEdit{})
	if err != nil || !d.Identical {
		t.Errorf("after ignore case: %+v %v", d, err)
	}
	if a.unsaved() != 0 {
		t.Error("unsaved before edits")
	}
	a.Rediff(v.ID, TextEdit{Left: str("x"), Right: str("y")})
	if n := a.unsaved(); n != 2 {
		t.Errorf("unsaved = %d, want 2", n)
	}
	// Editing back to the saved text is not unsaved.
	a.Rediff(v.ID, TextEdit{Left: str("Hello")})
	if n := a.unsaved(); n != 1 {
		t.Errorf("unsaved = %d, want 1", n)
	}
	// A reloaded frontend starts over: old comparisons are forgotten.
	a.Initial()
	if n := a.unsaved(); n != 0 {
		t.Errorf("unsaved after Initial = %d, want 0", n)
	}
	if _, err := a.Rediff(v.ID, TextEdit{}); err == nil {
		t.Error("comparison still open after Initial")
	}
}

func TestReloadText(t *testing.T) {
	dir := t.TempDir()
	left := write(t, dir, "l.txt", "caf\xe9\n") // Windows-1252 by fallback
	right := write(t, dir, "r.txt", "same\n")
	a := newApp(t)
	v, _ := a.CompareText(left, right, "")
	if v.Left.Encoding != "Windows-1252" || v.LeftLines[0] != "café" {
		t.Fatalf("loaded %+v %q", v.Left, v.LeftLines)
	}
	a.Rediff(v.ID, TextEdit{Left: str("edited"), Right: str("also edited")})

	// Reopen the left as ISO-8859-1: the left's edits are discarded, the
	// right's are kept.
	v2, err := a.ReloadText(v.ID, "left", "ISO-8859-1")
	if err != nil {
		t.Fatal(err)
	}
	if v2.ID != v.ID || v2.Left.Encoding != "ISO-8859-1" || v2.LeftLines[0] != "café" || v2.LeftDirty {
		t.Errorf("reopened left: %+v %q", v2.Left, v2.LeftLines)
	}
	if !reflect.DeepEqual(v2.RightLines, []string{"also edited"}) || !v2.RightDirty {
		t.Errorf("right not kept: %q dirty=%v", v2.RightLines, v2.RightDirty)
	}
	v3, err := a.ReloadText(v.ID, "both", "")
	if err != nil || v3.RightLines[0] != "same" || v3.RightDirty || v3.Left.Encoding != "Windows-1252" {
		t.Errorf("reload both: %+v %v", v3, err)
	}
	if _, err := a.ReloadText(v.ID, "up", ""); err == nil {
		t.Error("bad side accepted")
	}
	os.Remove(right)
	if _, err := a.ReloadText(v.ID, "right", ""); err == nil || !strings.Contains(err.Error(), "doesn't exist") {
		t.Errorf("reload of deleted file: %v", err)
	}
}

func TestLineDiff(t *testing.T) {
	a := newApp(t)
	got := a.LineDiff("color 😀", "colour 😀!")
	// "u" inserted at 4, "!" at the end (after a two-unit emoji).
	if !reflect.DeepEqual(got.Left, [][2]int{}) || !reflect.DeepEqual(got.Right, [][2]int{{4, 5}, {9, 10}}) {
		t.Errorf("LineDiff = %+v", got)
	}
}

// External changes are reported once; our own saves are not.
func TestFileChangedEvents(t *testing.T) {
	dir := t.TempDir()
	left, right := write(t, dir, "l.txt", "1\n"), write(t, dir, "r.txt", "2\n")
	a := newApp(t)
	var mu sync.Mutex
	var events []FileChange
	a.emit = func(name string, data any) {
		if name == FileChangedEvent {
			mu.Lock()
			events = append(events, data.(FileChange))
			mu.Unlock()
		}
	}
	got := func() []FileChange {
		mu.Lock()
		defer mu.Unlock()
		return append([]FileChange(nil), events...)
	}
	wait := func(n int) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for len(got()) < n {
			if time.Now().After(deadline) {
				t.Fatalf("timed out waiting for %d events, got %+v", n, got())
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	v, err := a.CompareText(left, right, "")
	if err != nil {
		t.Fatal(err)
	}
	defer a.shutdown()

	// Our own save: no event.
	a.Rediff(v.ID, TextEdit{Left: str("1b")})
	if _, err := a.SaveText(v.ID, "left", ""); err != nil {
		t.Fatal(err)
	}
	time.Sleep(400 * time.Millisecond)
	if e := got(); len(e) != 0 {
		t.Fatalf("own save reported: %+v", e)
	}

	// Another program rewrites the right file by rename.
	tmp := filepath.Join(dir, "r.tmp")
	os.WriteFile(tmp, []byte("changed\n"), 0o644)
	os.Rename(tmp, right)
	wait(1)
	if e := got()[0]; e.ID != v.ID || e.Side != "right" || e.Deleted {
		t.Errorf("event = %+v", e)
	}
	// Touching it again with the same content doesn't repeat the report.
	os.WriteFile(right, []byte("changed\n"), 0o644)
	time.Sleep(400 * time.Millisecond)
	if n := len(got()); n != 1 {
		t.Errorf("repeated report: %+v", got())
	}
	// Deletion is reported.
	os.Remove(left)
	wait(2)
	if e := got()[1]; e.Side != "left" || !e.Deleted {
		t.Errorf("delete event = %+v", e)
	}
	// After close, nothing more.
	a.CloseText(v.ID)
	os.WriteFile(right, []byte("again\n"), 0o644)
	time.Sleep(400 * time.Millisecond)
	if n := len(got()); n != 2 {
		t.Errorf("event after close: %+v", got())
	}
}
