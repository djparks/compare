// Package editor holds the editable state of one side of a text comparison:
// the file as last loaded or saved, the current text, and the format to save
// it in (encoding, BOM, line endings).
//
// Typing, undo and redo happen in the frontend (CodeMirror keeps its own
// rope and history per side); after an edit the frontend sends the whole
// text here. A Doc re-derives each line's terminator from the saved file,
// so saving an edited file changes only the lines that were edited, even in
// a file with mixed line endings, and writes it back atomically.
package editor

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"compare/internal/diff"
	"compare/internal/textio"
)

// Doc is one editable side of a comparison.
type Doc struct {
	path  string
	saved *textio.File // as on disk after the last load or save
	lines []string     // current text, without terminators
	enc   textio.Encoding
	bom   bool
	// eol, when not EOLNone, converts every line to this terminator. With
	// EOLNone each line keeps the terminator it had when saved.
	eol textio.EOL
}

// New returns a Doc for a loaded text file. f must not be binary.
func New(f *textio.File) *Doc {
	return &Doc{path: f.Path, saved: f, lines: f.Lines, enc: f.Encoding, bom: f.BOM}
}

// Path is where the Doc was loaded from or last saved to.
func (d *Doc) Path() string { return d.path }

// Saved is the file as on disk after the last load or save.
func (d *Doc) Saved() *textio.File { return d.saved }

// Lines returns the current text. The caller must not modify it.
func (d *Doc) Lines() []string { return d.lines }

// SplitText splits editor text (lines joined with "\n") into lines. The
// empty text has no lines: an emptied buffer saves as an empty file.
func SplitText(text string) []string {
	if text == "" {
		return nil
	}
	return strings.Split(text, "\n")
}

// SetText replaces the current text with the editor's text.
func (d *Doc) SetText(text string) { d.lines = SplitText(text) }

// Encoding returns the encoding and BOM the Doc will be saved with.
func (d *Doc) Encoding() (textio.Encoding, bool) { return d.enc, d.bom }

// SetEncoding changes the encoding used when saving (a conversion, not a
// reinterpretation; reload the file for that).
func (d *Doc) SetEncoding(enc textio.Encoding, bom bool) error {
	if _, err := textio.ParseEncoding(enc.String()); err != nil {
		return fmt.Errorf("editor: %w", err)
	}
	if bom && !enc.CanBOM() {
		return fmt.Errorf("editor: %s has no byte order mark", enc)
	}
	d.enc, d.bom = enc, bom
	return nil
}

// SetLineEnding converts every line ending to eol when saving.
func (d *Doc) SetLineEnding(eol textio.EOL) error {
	switch eol {
	case textio.LF, textio.CRLF, textio.CR:
		d.eol = eol
		return nil
	}
	return fmt.Errorf("editor: invalid line ending %v", eol)
}

// LineEnding is the most common terminator the Doc will be saved with, and
// whether it will have more than one kind.
func (d *Doc) LineEnding() (textio.EOL, bool) {
	return d.File().LineEnding()
}

// eols returns the terminator for each current line:
//   - with a forced line ending, that one;
//   - otherwise, for a line unchanged since the last save, its saved
//     terminator; for a new or edited line, the file's most common one;
//   - the last line keeps the file's final-newline state.
func (d *Doc) eols() []textio.EOL {
	n := len(d.lines)
	if d.eol == textio.EOLNone && slices.Equal(d.lines, d.saved.Lines) {
		return d.saved.EOLs
	}
	out := make([]textio.EOL, n)
	if n == 0 {
		return out
	}
	dominant, mixed := d.saved.LineEnding()
	if d.eol != textio.EOLNone {
		dominant, mixed = d.eol, false
	}
	for i := range out {
		out[i] = dominant
	}
	if mixed {
		// Only a file with mixed endings needs the (linear-space, fast)
		// diff to tell which lines are unchanged.
		ops, err := diff.Compare(diff.Input{Keys: d.saved.Lines}, diff.Input{Keys: d.lines}, diff.Options{Algorithm: diff.Histogram})
		if err == nil {
			for _, op := range ops {
				if op.Kind == diff.OpEqual {
					out[op.B] = d.saved.EOLs[op.A]
				}
			}
		}
	}
	for i := range out[:n-1] {
		if out[i] == textio.EOLNone { // was the last line; no longer is
			out[i] = dominant
		}
	}
	if d.saved.FinalNewline() {
		if out[n-1] == textio.EOLNone {
			out[n-1] = dominant
		}
	} else {
		out[n-1] = textio.EOLNone
	}
	return out
}

// File returns the current content as a file: what Save would write.
func (d *Doc) File() *textio.File {
	return &textio.File{
		Path:     d.path,
		ModTime:  d.saved.ModTime,
		Encoding: d.enc,
		BOM:      d.bom,
		Lines:    d.lines,
		EOLs:     d.eols(),
	}
}

// Dirty reports whether saving would change the file on disk.
func (d *Doc) Dirty() bool {
	if d.enc != d.saved.Encoding || d.bom != d.saved.BOM || !slices.Equal(d.lines, d.saved.Lines) {
		return true
	}
	return d.eol != textio.EOLNone && !slices.Equal(d.eols(), d.saved.EOLs)
}

// Encode returns the bytes Save would write.
func (d *Doc) Encode() ([]byte, error) {
	if !d.Dirty() {
		return d.saved.Data, nil
	}
	return d.File().Encode()
}

// Save writes the Doc to path ("" means its own path) and makes that the
// saved state. The write is atomic: a temporary file in the same folder is
// renamed over the target, so a failed save never leaves a half-written
// file. A symlink is followed, so the link itself survives.
func (d *Doc) Save(path string) error {
	if path == "" {
		path = d.path
	}
	data, err := d.Encode()
	if err != nil {
		return err
	}
	if err := WriteFileAtomic(path, data); err != nil {
		return err
	}
	f := d.File()
	f.Path, f.Data = path, data
	if fi, err := os.Stat(path); err == nil {
		f.ModTime = fi.ModTime()
	}
	d.saved, d.path, d.eol = f, path, textio.EOLNone
	return nil
}

// Replace discards edits and format changes and adopts a freshly loaded
// file (a reload).
func (d *Doc) Replace(f *textio.File) {
	*d = *New(f)
}

// WriteFileAtomic writes data to path via a temporary file and a rename,
// keeping an existing file's permissions (0644 for a new file).
func WriteFileAtomic(path string, data []byte) (err error) {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	mode := os.FileMode(0o644)
	if fi, err := os.Stat(path); err == nil {
		if !fi.Mode().IsRegular() {
			return fmt.Errorf("%s isn't a regular file", path)
		}
		mode = fi.Mode().Perm()
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = os.Remove(tmp.Name())
		}
	}()
	if _, err = tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err = tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	if err = os.Chmod(tmp.Name(), mode); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
