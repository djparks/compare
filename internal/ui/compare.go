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
// editing and saving) until CloseText.
func (a *App) CompareText(left, right string) (*TextView, error) {
	st, _ := a.store.Settings()
	v, ld, rd, err := BuildTextView(left, right, st)
	if err != nil {
		return nil, err
	}
	a.addRecent(settings.Text, left, right)
	if ld == nil {
		return v, nil // binary: nothing to edit
	}
	c := &textCompare{docs: [2]*editor.Doc{ld, rd}}
	// Restore the pair's alignments and isolations from last time.
	if stored, swapped, err := a.sessions.Load(left, right); err == nil && !stored.IsZero() {
		cons, dropped := resolveConstraints(stored, ld.Lines(), rd.Lines(), swapped)
		if !cons.empty() {
			nv, err := textView(ld, rd, st, cons)
			if err != nil {
				return nil, err
			}
			v = nv
			c.cons = cons
		}
		v.Notice = droppedNotice(dropped, "from last time couldn't be found in the files")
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
// changed (lines joined with "\n"), or null for an unchanged side; and the
// alignments and isolations, by current line numbers, or null to keep them.
type TextEdit struct {
	Left        *string        `json:"left"`
	Right       *string        `json:"right"`
	Constraints *ConstraintSet `json:"constraints"`
}

// Rediff applies edits and compares the current texts again with the
// current settings. With no edits it re-diffs after a settings change.
func (a *App) Rediff(id int, edit TextEdit) (*DiffData, error) {
	c, err := a.compare(id)
	if err != nil {
		return nil, err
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
		a.remember(c)
	}
	st, _ := a.store.Settings()
	d, err := diffDocs(c.docs[0], c.docs[1], st, c.cons)
	if err != nil {
		return nil, err
	}
	d.Notice = droppedNotice(dropped, "no longer fit the files")
	return d, nil
}

// remember stores c's constraints for its pair of files. c.mu must be held.
// Storing is best effort: failing to remember shouldn't fail an edit.
func (a *App) remember(c *textCompare) {
	l, r := c.docs[0], c.docs[1]
	_ = a.sessions.Save(l.Path(), r.Path(), c.cons.refs(l.Lines(), r.Lines()))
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
	d := c.docs[i]
	old := d.Path()
	if err := d.Save(path); err != nil {
		return nil, fmt.Errorf("couldn't save the %s file: %w", side, err)
	}
	c.seen[i] = nil
	if d.Path() != old {
		a.watchSide(id, c, i)
		a.addRecent(settings.Text, c.docs[0].Path(), c.docs[1].Path())
	}
	a.remember(c)
	return &SaveResult{Info: docInfo(d), Dirty: d.Dirty()}, nil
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
	dd, err := diffDocs(c.docs[0], c.docs[1], st, c.cons)
	if err != nil {
		return nil, err
	}
	return &FormatChange{SaveResult: SaveResult{Info: docInfo(d), Dirty: d.Dirty()}, Diff: dd}, nil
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
		f, err := loadSide(sideNames[i], c.docs[i].Path(), st, force)
		if err != nil {
			return nil, err
		}
		if f.Binary {
			return nil, fmt.Errorf("%s: %s is now a binary file; open it again to compare it", sideNames[i], f.Path)
		}
		files[i] = f
	}
	// Constraints follow their lines' content into the reloaded text.
	refs := c.cons.refs(c.docs[0].Lines(), c.docs[1].Lines())
	for i, f := range files {
		c.docs[i].Replace(f)
		c.seen[i] = nil
	}
	cons, dropped := resolveConstraints(refs, c.docs[0].Lines(), c.docs[1].Lines(), false)
	c.cons = cons
	a.remember(c)
	v, err := textView(c.docs[0], c.docs[1], st, cons)
	if err != nil {
		return nil, err
	}
	v.ID = id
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
