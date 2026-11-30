package ui

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	"compare/internal/diff"
	"compare/internal/editor"
	"compare/internal/rules"
	"compare/internal/session"
	"compare/internal/settings"
	"compare/internal/textio"
	"compare/internal/watch"
)

// textCompare is an open, editable text comparison. The frontend edits the
// text; Go holds what it needs to re-diff and save.
type textCompare struct {
	mu   sync.Mutex
	docs [2]*editor.Doc // left, right
	stop [2]func()      // file watches
	// seen is the disk content last reported as changed, so one external
	// change isn't reported again on every later event.
	seen [2][]byte
	// cons are the alignments and isolations in effect (sanitized).
	cons ConstraintSet
	// rules are the comparison's own rules (file type, replacements).
	rules cmpRules
	// conv names the converter that produced each side's text ("" for a
	// plain file); converted sides can't be saved over the original.
	conv [2]string
	// orig holds a converted side's original bytes, to tell its own changes
	// on disk from ours.
	orig [2][]byte
	// session is the named session this comparison is bound to ("" for the
	// pair's auto-saved session); filter and minor are the view state kept
	// there.
	session   string
	filter    string
	minor     bool
	bookmarks []BookmarkSpec
}

// BookmarkSpec is a bookmarked line: 1-based Line on Side.
type BookmarkSpec struct {
	Side string `json:"side"`
	Line int    `json:"line"`
}

// SetBookmarks replaces a text comparison's bookmarks (by current line
// numbers) and saves them in its session.
func (a *App) SetBookmarks(id int, list []BookmarkSpec) error {
	c, err := a.compare(id)
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.bookmarks = c.bookmarks[:0]
	for _, b := range list {
		i, err := sideIndex(b.Side)
		if err == nil && b.Line >= 1 && b.Line <= len(c.docs[i].Lines()) {
			c.bookmarks = append(c.bookmarks, b)
		}
	}
	_, err = a.remember(c)
	return err
}

// bookmarkRefs stores bookmarks by content.
func (c *textCompare) bookmarkRefs() []session.Bookmark {
	var out []session.Bookmark
	for _, b := range c.bookmarks {
		i, _ := sideIndex(b.Side)
		out = append(out, session.Bookmark{Side: b.Side, Line: session.Ref(c.docs[i].Lines(), b.Line-1)})
	}
	return out
}

// resolveBookmarks finds stored bookmarks in the current lines (swapped:
// stored for the pair the other way round). Lost ones are dropped.
func resolveBookmarks(list []session.Bookmark, left, right []string, swapped bool) []BookmarkSpec {
	out := []BookmarkSpec{}
	for _, b := range list {
		side := b.Side
		if swapped {
			side = map[string]string{"left": "right", "right": "left"}[side]
		}
		lines := left
		if side == "right" {
			lines = right
		}
		if n, ok := session.Resolve(lines, b.Line); ok {
			out = append(out, BookmarkSpec{Side: side, Line: n + 1})
		}
	}
	return out
}

// readOriginals keeps the original bytes of converted sides.
func (c *textCompare) readOriginals() {
	for i := range c.docs {
		c.orig[i] = nil
		if c.conv[i] != "" {
			c.orig[i], _ = os.ReadFile(c.docs[i].Path())
		}
	}
}

// info describes side i, including the converter that made its text. c.mu
// must be held.
func (c *textCompare) info(i int) FileInfo {
	fi := docInfo(c.docs[i])
	fi.Converter = c.conv[i]
	if c.conv[i] != "" {
		fi.Size = int64(len(c.orig[i]))
	}
	return fi
}

// FileChange is the "file-changed" event: a compared file changed on disk
// (by another program) since it was loaded or saved here.
type FileChange struct {
	ID      int    `json:"id"`
	Side    string `json:"side"` // "left" or "right"
	Deleted bool   `json:"deleted"`
}

// FileChangedEvent is the name of the event carrying a FileChange.
const FileChangedEvent = "file-changed"

func sideIndex(side string) (int, error) {
	switch side {
	case "left":
		return 0, nil
	case "right":
		return 1, nil
	}
	return 0, fmt.Errorf("unknown side %q", side)
}

var sideNames = [2]string{"left", "right"}

func (a *App) compare(id int) (*textCompare, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	c := a.compares[id]
	if c == nil {
		return nil, errors.New("this comparison is no longer open; reload it")
	}
	return c, nil
}

// CompareText loads and compares two files with the saved settings, and
// records the pair in the recent list. Text comparisons stay open (for
// editing and saving) until CloseText. sessionID, when not "", is a named
// session to restore and keep up to date; otherwise the pair's auto-saved
// session is used.
func (a *App) CompareText(left, right, sessionID string) (*TextView, error) {
	st, _ := a.store.Settings()
	ld, rd, conv, err := loadPair(left, right, st)
	if err != nil {
		return nil, err
	}
	a.addRecent(settings.Text, left, right)
	if ld == nil {
		v, _, _, err := binaryView(left, right, st, nil)
		return v, err // binary: nothing to edit
	}
	c := &textCompare{docs: [2]*editor.Doc{ld, rd}, conv: conv, session: sessionID}
	c.readOriginals()
	// Restore the session: alignments, isolations, rules and view.
	x, swapped, found, notice := a.findSession(session.Text, left, right, sessionID)
	if notice != "" || !found || x.Name == "" {
		c.session = ""
	}
	if found && x.Text != nil {
		stored := x.Text.Constraints
		cons, dropped := resolveConstraints(stored, ld.Lines(), rd.Lines(), swapped)
		c.cons = cons
		c.rules = storedRules(stored, swapped, st)
		c.filter, c.minor = x.Text.Filter, x.Text.Minor
		c.bookmarks = resolveBookmarks(x.Text.Bookmarks, ld.Lines(), rd.Lines(), swapped)
		notice = join(notice, droppedNotice(dropped, "from last time couldn't be found in the files"))
	}
	v, err := textView(ld, rd, st, c.cons, c.rules)
	if err != nil {
		return nil, err
	}
	v.Notice = notice
	v.Left, v.Right = c.info(0), c.info(1)
	v.Filter, v.Minor = c.filter, c.minor
	v.Bookmarks = append([]BookmarkSpec{}, c.bookmarks...)
	if c.session != "" {
		v.Session = namedInfo(x)
	}
	a.mu.Lock()
	a.nextID++
	v.ID = a.nextID
	a.compares[v.ID] = c
	a.mu.Unlock()
	c.mu.Lock()
	a.watchSide(v.ID, c, 0)
	a.watchSide(v.ID, c, 1)
	c.mu.Unlock()
	return v, nil
}

// storedRules restores a pair's own rules: replacements (swapped back if
// the pair was stored the other way round) and a chosen file type that
// still exists.
func storedRules(sc session.Constraints, swapped bool, st settings.Settings) cmpRules {
	var r cmpRules
	for _, rep := range sc.Replacements {
		if swapped {
			rep.Left, rep.Right = rep.Right, rep.Left
		}
		r.Replacements = append(r.Replacements, rep)
	}
	if rules.ValidateReplacements(r.Replacements) != nil {
		r.Replacements = nil
	}
	if sc.FileType == rules.EverythingElse || rules.FindType(st.FileTypes, sc.FileType) != nil {
		r.FileType = sc.FileType
	}
	return r
}

// CloseText forgets a comparison (its tab closed or reloaded). Its
// alignments and isolations are remembered for the next time the same files
// are compared.
func (a *App) CloseText(id int) {
	a.mu.Lock()
	c := a.compares[id]
	delete(a.compares, id)
	a.mu.Unlock()
	if c != nil {
		c.mu.Lock()
		a.remember(c)
		for i := range c.stop {
			if c.stop[i] != nil {
				c.stop[i]()
				c.stop[i] = nil
			}
		}
		c.mu.Unlock()
	}
}

// TextEdit carries edited text for Rediff: the whole text of each side that
// changed (lines joined with "\n"), or null for an unchanged side; the
// alignments and isolations, by current line numbers, or null to keep them;
// and, when not null, a new file type ("" picks one by file name) or
// replacements.
type TextEdit struct {
	Left         *string              `json:"left"`
	Right        *string              `json:"right"`
	Constraints  *ConstraintSet       `json:"constraints"`
	FileType     *string              `json:"fileType"`
	Replacements *[]rules.Replacement `json:"replacements"`
}

// Rediff applies edits and compares the current texts again with the
// current settings. With no edits it re-diffs after a settings change.
func (a *App) Rediff(id int, edit TextEdit) (*DiffData, error) {
	c, err := a.compare(id)
	if err != nil {
		return nil, err
	}
	st, _ := a.store.Settings()
	if edit.Replacements != nil {
		if err := rules.ValidateReplacements(*edit.Replacements); err != nil {
			return nil, err
		}
	}
	if edit.FileType != nil && *edit.FileType != "" && *edit.FileType != rules.EverythingElse && rules.FindType(st.FileTypes, *edit.FileType) == nil {
		return nil, fmt.Errorf("there is no file type named %q", *edit.FileType)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if edit.Left != nil {
		c.docs[0].SetText(*edit.Left)
	}
	if edit.Right != nil {
		c.docs[1].SetText(*edit.Right)
	}
	dropped := 0
	if edit.Constraints != nil {
		c.cons, dropped = edit.Constraints.sanitize(len(c.docs[0].Lines()), len(c.docs[1].Lines()))
	}
	if edit.FileType != nil {
		c.rules.FileType = *edit.FileType
	}
	if edit.Replacements != nil {
		c.rules.Replacements = *edit.Replacements
	}
	if edit.Constraints != nil || edit.FileType != nil || edit.Replacements != nil {
		a.remember(c)
	}
	d, err := diffDocs(c.docs[0], c.docs[1], st, c.cons, c.rules)
	if err != nil {
		return nil, err
	}
	d.Notice = droppedNotice(dropped, "no longer fit the files")
	return d, nil
}

// remember writes c's state (alignments, isolations, rules, view) to its
// session and returns the session. c.mu must be held. Callers that don't
// need the session ignore errors: failing to remember shouldn't fail an
// edit.
func (a *App) remember(c *textCompare) (session.Session, error) {
	l, r := c.docs[0], c.docs[1]
	sc := c.cons.refs(l.Lines(), r.Lines())
	sc.Replacements, sc.FileType = c.rules.Replacements, c.rules.FileType
	fill := func(x *session.Session) {
		x.Text = &session.TextState{Constraints: sc, Filter: c.filter, Minor: c.minor, Bookmarks: c.bookmarkRefs()}
	}
	x, err := a.sessions.Update(c.session, session.Text, l.Path(), r.Path(), fill)
	if errors.Is(err, session.ErrNotFound) && c.session != "" {
		c.session = "" // the named session was deleted: keep the pair's state
		x, err = a.sessions.Update("", session.Text, l.Path(), r.Path(), fill)
	}
	return x, err
}

// SaveResult describes a side after saving or a format change.
type SaveResult struct {
	Info  FileInfo `json:"info"`
	Dirty bool     `json:"dirty"`
}

// SaveText saves one side to path, or to its own file when path is "".
// Saving to a new path ("save as") switches the side to that file.
func (a *App) SaveText(id int, side, path string) (*SaveResult, error) {
	i, err := sideIndex(side)
	if err != nil {
		return nil, err
	}
	c, err := a.compare(id)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conv[i] != "" && path == "" {
		return nil, fmt.Errorf("the %s side is text made by the converter %s; use Save As to keep it as a text file", side, c.conv[i])
	}
	d := c.docs[i]
	old := d.Path()
	if err := d.Save(path); err != nil {
		return nil, fmt.Errorf("couldn't save the %s file: %w", side, err)
	}
	c.seen[i] = nil
	if d.Path() != old {
		c.conv[i], c.orig[i] = "", nil // saved as a plain text file
		a.watchSide(id, c, i)
		a.addRecent(settings.Text, c.docs[0].Path(), c.docs[1].Path())
	}
	a.remember(c)
	return &SaveResult{Info: c.info(i), Dirty: d.Dirty()}, nil
}

// FormatChange is the result of SetFormat: the side's new description, and
// a fresh diff (line endings take part in comparing unless ignored).
type FormatChange struct {
	SaveResult
	Diff *DiffData `json:"diff"`
}

// SetFormat changes the encoding ("" keeps it), BOM, and line ending ("" or
// "keep" leaves each line's own) one side will be saved with.
func (a *App) SetFormat(id int, side, encoding string, bom bool, lineEnding string) (*FormatChange, error) {
	i, err := sideIndex(side)
	if err != nil {
		return nil, err
	}
	c, err := a.compare(id)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	d := c.docs[i]
	if encoding != "" {
		enc, err := textio.ParseEncoding(encoding)
		if err != nil {
			return nil, err
		}
		if err := d.SetEncoding(enc, bom); err != nil {
			return nil, err
		}
	}
	if lineEnding != "" && lineEnding != "keep" {
		eol, err := parseEOL(lineEnding)
		if err != nil {
			return nil, err
		}
		if err := d.SetLineEnding(eol); err != nil {
			return nil, err
		}
	}
	st, _ := a.store.Settings()
	dd, err := diffDocs(c.docs[0], c.docs[1], st, c.cons, c.rules)
	if err != nil {
		return nil, err
	}
	return &FormatChange{SaveResult: SaveResult{Info: c.info(i), Dirty: d.Dirty()}, Diff: dd}, nil
}

func parseEOL(s string) (textio.EOL, error) {
	for _, e := range []textio.EOL{textio.LF, textio.CRLF, textio.CR} {
		if e.String() == s {
			return e, nil
		}
	}
	return 0, fmt.Errorf("unknown line ending %q", s)
}

// ReloadText reloads one side ("left", "right") or both ("both") from disk,
// discarding its edits. encoding, if not "", decodes the side(s) with that
// encoding instead of detecting it ("reopen with encoding").
func (a *App) ReloadText(id int, side, encoding string) (*TextView, error) {
	c, err := a.compare(id)
	if err != nil {
		return nil, err
	}
	var which []int
	if side == "both" {
		which = []int{0, 1}
	} else {
		i, err := sideIndex(side)
		if err != nil {
			return nil, err
		}
		which = []int{i}
	}
	var force *textio.Encoding
	if encoding != "" {
		enc, err := textio.ParseEncoding(encoding)
		if err != nil {
			return nil, err
		}
		force = &enc
	}
	st, _ := a.store.Settings()
	c.mu.Lock()
	defer c.mu.Unlock()
	files := map[int]*textio.File{}
	for _, i := range which {
		f, conv, err := loadSide(sideNames[i], c.docs[i].Path(), st, force)
		if err != nil {
			return nil, err
		}
		c.conv[i] = conv
		if f.Binary {
			return nil, fmt.Errorf("%s: %s is now a binary file; open it again to compare it", sideNames[i], f.Path)
		}
		files[i] = f
	}
	// Constraints and bookmarks follow their lines' content into the
	// reloaded text.
	refs := c.cons.refs(c.docs[0].Lines(), c.docs[1].Lines())
	marks := c.bookmarkRefs()
	for i, f := range files {
		c.docs[i].Replace(f)
		c.seen[i] = nil
	}
	cons, dropped := resolveConstraints(refs, c.docs[0].Lines(), c.docs[1].Lines(), false)
	c.cons = cons
	c.bookmarks = resolveBookmarks(marks, c.docs[0].Lines(), c.docs[1].Lines(), false)
	a.remember(c)
	v, err := textView(c.docs[0], c.docs[1], st, cons, c.rules)
	if err != nil {
		return nil, err
	}
	v.ID = id
	v.Bookmarks = append([]BookmarkSpec{}, c.bookmarks...)
	c.readOriginals()
	v.Left, v.Right = c.info(0), c.info(1)
	v.Notice = droppedNotice(dropped, "couldn't be found in the reloaded file")
	return v, nil
}

// LineSpans are character-level highlights for the line details pane, as
// UTF-16 offsets.
type LineSpans struct {
	Left  [][2]int `json:"left"`
	Right [][2]int `json:"right"`
}

// LineDiff compares two lines character by character.
func (a *App) LineDiff(left, right string) LineSpans {
	l, r := diff.Intraline(left, right, diff.Chars)
	out := LineSpans{Left: utf16Spans(left, l), Right: utf16Spans(right, r)}
	if out.Left == nil {
		out.Left = [][2]int{}
	}
	if out.Right == nil {
		out.Right = [][2]int{}
	}
	return out
}

// unsaved counts sides with unsaved changes across open comparisons.
func (a *App) unsaved() int {
	a.mu.Lock()
	list := make([]*textCompare, 0, len(a.compares))
	for _, c := range a.compares {
		list = append(list, c)
	}
	a.mu.Unlock()
	n := 0
	for _, c := range list {
		c.mu.Lock()
		for _, d := range c.docs {
			if d.Dirty() {
				n++
			}
		}
		c.mu.Unlock()
	}
	return n
}

// closeAll forgets every open comparison.
func (a *App) closeAll() {
	a.mu.Lock()
	ids := make([]int, 0, len(a.compares))
	for id := range a.compares {
		ids = append(ids, id)
	}
	a.mu.Unlock()
	for _, id := range ids {
		a.CloseText(id)
	}
}

func (a *App) shutdown() {
	a.closeAll()
	a.closeFolders()
	a.mu.Lock()
	w := a.watcher
	a.mu.Unlock()
	if w != nil {
		_ = w.Close()
	}
}

// watchSide (re)starts watching side i's file. c.mu must be held.
func (a *App) watchSide(id int, c *textCompare, i int) {
	if c.stop[i] != nil {
		c.stop[i]()
		c.stop[i] = nil
	}
	a.mu.Lock()
	if a.watcher == nil {
		// Without a watcher (say, out of file descriptors) everything else
		// still works; external changes just aren't noticed.
		a.watcher, _ = watch.New(150 * time.Millisecond)
	}
	w := a.watcher
	a.mu.Unlock()
	if w == nil {
		return
	}
	stop, err := w.Watch(c.docs[i].Path(), func() { a.checkDisk(id, c, i) })
	if err == nil {
		c.stop[i] = stop
	}
}

// checkDisk runs after a file event: it reports the change unless the
// file's content is what was loaded or saved here (our own save, a touch).
func (a *App) checkDisk(id int, c *textCompare, i int) {
	c.mu.Lock()
	path := c.docs[i].Path()
	saved := c.docs[i].Saved().Data
	if c.conv[i] != "" {
		saved = c.orig[i]
	}
	data, err := os.ReadFile(path)
	ev := FileChange{ID: id, Side: sideNames[i]}
	switch {
	case err != nil:
		ev.Deleted = true
		data = nil
	case bytes.Equal(data, saved):
		c.seen[i] = nil
		c.mu.Unlock()
		return
	}
	if c.seen[i] != nil && bytes.Equal(c.seen[i], data) {
		c.mu.Unlock()
		return
	}
	if data == nil {
		data = []byte{} // remember "deleted" as seen too
	}
	c.seen[i] = data
	c.mu.Unlock()
	a.emit(FileChangedEvent, ev)
}
