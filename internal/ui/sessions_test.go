package ui

import (
	"strings"
	"testing"

	"compare/internal/fsx"
	"compare/internal/settings"
)

func TestTextSessionAutoSave(t *testing.T) {
	dir := t.TempDir()
	l, r := write(t, dir, "a.txt", "1\n2\n"), write(t, dir, "b.txt", "1\n3\n")
	a := newApp(t)
	v, _ := a.CompareText(l, r, "")
	if v.Session != nil || v.Filter != "" {
		t.Fatalf("fresh pair: %+v %q", v.Session, v.Filter)
	}
	if err := a.SetTextView(v.ID, "diffs", true); err != nil {
		t.Fatal(err)
	}
	a.CloseText(v.ID)
	v, _ = a.CompareText(l, r, "")
	if v.Filter != "diffs" || !v.Minor {
		t.Errorf("view not restored: %q %v", v.Filter, v.Minor)
	}
	// The other way round finds it too.
	v2, _ := a.CompareText(r, l, "")
	if v2.Filter != "diffs" {
		t.Errorf("swapped: %q", v2.Filter)
	}
}

func TestNamedTextSession(t *testing.T) {
	dir := t.TempDir()
	l, r := write(t, dir, "a.txt", "1\n2\n"), write(t, dir, "b.txt", "1\n3\n")
	a := newApp(t)
	v, _ := a.CompareText(l, r, "")
	cons := ConstraintSet{Isolations: []IsolationSpec{{Side: "left", Lines: [2]int{2, 2}}}}
	if _, err := a.Rediff(v.ID, TextEdit{Constraints: &cons}); err != nil {
		t.Fatal(err)
	}
	info, err := a.SaveSession("text", v.ID, "Review", "Work")
	if err != nil || info.Name != "Review" || info.Group != "Work" || info.Left != l {
		t.Fatalf("SaveSession %+v %v", info, err)
	}
	if _, err := a.SaveSession("text", v.ID, "review", ""); err == nil {
		t.Error("duplicate name accepted")
	}
	// Changes now go to the named session, not the pair's auto-saved one.
	a.SetTextView(v.ID, "same", false)
	a.CloseText(v.ID)
	auto, _ := a.CompareText(l, r, "")
	if auto.Filter != "" || len(auto.Constraints.Isolations) != 1 {
		t.Errorf("auto session: filter %q, cons %+v", auto.Filter, auto.Constraints)
	}
	a.CloseText(auto.ID)
	spec, err := a.OpenSession(info.ID)
	if err != nil || spec.Session != info.ID || spec.Title != "Review" || spec.Kind != settings.Text {
		t.Fatalf("OpenSession %+v %v", spec, err)
	}
	named, _ := a.CompareText(spec.Left, spec.Right, spec.Session)
	if named.Session == nil || named.Session.Name != "Review" || named.Filter != "same" || len(named.Constraints.Isolations) != 1 {
		t.Errorf("named session: %+v %q %+v", named.Session, named.Filter, named.Constraints)
	}
	list, _ := a.Sessions()
	if len(list) != 1 || list[0].ID != info.ID {
		t.Errorf("Sessions %+v", list)
	}
	if r, err := a.RenameSession(info.ID, "Final review", ""); err != nil || r.Name != "Final review" {
		t.Errorf("rename %+v %v", r, err)
	}
	// Deleting it: the open comparison carries on with the auto-saved session.
	if err := a.DeleteSession(info.ID); err != nil {
		t.Fatal(err)
	}
	if err := a.SetTextView(named.ID, "context", false); err != nil {
		t.Fatal(err)
	}
	a.CloseText(named.ID)
	after, _ := a.CompareText(l, r, "")
	if after.Filter != "context" {
		t.Errorf("after delete: %q", after.Filter)
	}
	// A deleted session's tab reopens on the pair, with a notice.
	gone, err := a.CompareText(l, r, info.ID)
	if err != nil || gone.Session != nil || !strings.Contains(gone.Notice, "no longer exists") {
		t.Errorf("gone session: %+v %q %v", gone.Session, gone.Notice, err)
	}
}

func TestFolderAndSyncSessions(t *testing.T) {
	left, right := folders(t, map[string]string{"a": "1"}, map[string]string{"a": "2"})
	a := newApp(t)
	open, _ := a.OpenFolder(left, right, settings.Folder, "")
	o := open.Options
	o.Method = fsx.Content
	if _, err := a.ScanFolder(open.ID, &o); err != nil {
		t.Fatal(err)
	}
	a.SetFolderFilter(open.ID, "orphans")
	a.CloseFolder(open.ID)
	again, _ := a.OpenFolder(left, right, settings.Folder, "")
	if again.Options.Method != fsx.Content || again.Filter != "orphans" {
		t.Errorf("folder session: %+v %q", again.Options.Method, again.Filter)
	}

	s, _ := a.OpenFolder(left, right, settings.Sync, "")
	if s.Sync != nil {
		t.Errorf("new sync has choices: %+v", s.Sync)
	}
	ch := SyncChoices{Mode: "mirror-right"}
	ch.Trash = true
	if err := a.SetSyncChoices(s.ID, ch); err != nil {
		t.Fatal(err)
	}
	if err := a.SetSyncChoices(s.ID, SyncChoices{Mode: "sideways"}); err == nil {
		t.Error("bad mode accepted")
	}
	info, err := a.SaveSession("sync", s.ID, "Backup", "")
	if err != nil {
		t.Fatal(err)
	}
	// Opened the other way round, the direction turns around too.
	sw, _ := a.OpenFolder(right, left, settings.Sync, "")
	if sw.Sync == nil || sw.Sync.Mode != "mirror-left" || !sw.Sync.Trash {
		t.Errorf("swapped sync: %+v", sw.Sync)
	}
	named, _ := a.OpenFolder(left, right, settings.Sync, info.ID)
	if named.Session == nil || named.Session.Name != "Backup" || named.Sync.Mode != "mirror-right" {
		t.Errorf("named sync: %+v %+v", named.Session, named.Sync)
	}
}

func TestSessionFromCommandLine(t *testing.T) {
	dir := t.TempDir()
	l, r := write(t, dir, "a.txt", "1\n"), write(t, dir, "b.txt", "2\n")
	a := newApp(t)
	v, _ := a.CompareText(l, r, "")
	info, _ := a.SaveSession("text", v.ID, "Nightly", "")
	b := New(a.store, nil, "test")
	b.SetSession("nightly")
	st := b.Initial()
	if len(st.Tabs) != 1 || st.Tabs[0].Session != info.ID || st.Tabs[0].Title != "Nightly" {
		t.Errorf("tabs %+v", st.Tabs)
	}
	c := New(a.store, nil, "test")
	c.SetSession("nope")
	if st := c.Initial(); len(st.Tabs) != 0 || !strings.Contains(st.Warning, "no session named") {
		t.Errorf("unknown session: %+v", st)
	}
}

func TestBookmarksPersist(t *testing.T) {
	dir := t.TempDir()
	l, r := write(t, dir, "a.txt", "one\ntwo\nthree\n"), write(t, dir, "b.txt", "uno\ndos\n")
	a := newApp(t)
	v, _ := a.CompareText(l, r, "")
	if len(v.Bookmarks) != 0 {
		t.Fatalf("fresh: %v", v.Bookmarks)
	}
	if err := a.SetBookmarks(v.ID, []BookmarkSpec{{Side: "left", Line: 2}, {Side: "right", Line: 1}, {Side: "right", Line: 9}, {Side: "up", Line: 1}}); err != nil {
		t.Fatal(err)
	}
	a.CloseText(v.ID)
	// A line inserted above: the bookmark follows "two".
	write(t, dir, "a.txt", "zero\none\ntwo\nthree\n")
	v, _ = a.CompareText(l, r, "")
	want := []BookmarkSpec{{Side: "left", Line: 3}, {Side: "right", Line: 1}}
	if len(v.Bookmarks) != 2 || v.Bookmarks[0] != want[0] || v.Bookmarks[1] != want[1] {
		t.Errorf("restored %v, want %v", v.Bookmarks, want)
	}
	// Swapped: sides swap.
	a.CloseText(v.ID)
	sw, _ := a.CompareText(r, l, "")
	if len(sw.Bookmarks) != 2 || sw.Bookmarks[0].Side != "right" || sw.Bookmarks[1].Side != "left" {
		t.Errorf("swapped %v", sw.Bookmarks)
	}
}
