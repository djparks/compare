package ui

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"
	"unicode/utf8"

	"compare/internal/convert"
	"compare/internal/diff"
	"compare/internal/editor"
	"compare/internal/rules"
	"compare/internal/settings"
	"compare/internal/textio"
)

// FileInfo describes one side of a comparison.
type FileInfo struct {
	Path       string `json:"path"`
	Name       string `json:"name"`
	Size       int64  `json:"size"`
	ModTime    string `json:"modTime"` // RFC 3339
	Binary     bool   `json:"binary"`
	Encoding   string `json:"encoding"`
	BOM        bool   `json:"bom"`
	LineEnding string `json:"lineEnding"`
	Mixed      bool   `json:"mixedLineEndings"`
	Lines      int    `json:"lines"`
	// Converter names the external converter that produced the text
	// (the side is then read-only).
	Converter string `json:"converter,omitempty"`
}

// Row flags (the fourth element of each row).
const (
	FlagUnimportant = 1 << iota
	// FlagMoved marks a line of a moved block (see DiffData.Moves).
	FlagMoved
)

// RowSpans holds the intra-line highlights for one row, as UTF-16 offsets
// (what CodeMirror and JavaScript strings use).
type RowSpans struct {
	Row   int      `json:"row"`
	Left  [][2]int `json:"left,omitempty"`
	Right [][2]int `json:"right,omitempty"`
}

// DiffData is the result of diffing two texts. It is deliberately compact
// (Plan.md Risk 3): one small array per row, and highlights only for rows
// that have them.
type DiffData struct {
	// Rows holds [kind, leftLine, rightLine, flags]: kind as diff.RowKind
	// (0 same, 1 changed, 2 left-only, 3 right-only), 1-based line numbers
	// with 0 for a filler side, and Flag* bits.
	Rows  [][4]int   `json:"rows"`
	Spans []RowSpans `json:"spans"`
	// Hunks holds [startRow, endRow, unimportant(0/1)], end exclusive.
	Hunks [][3]int `json:"hunks"`

	Identical  bool    `json:"identical"`
	Algorithm  string  `json:"algorithm"`
	DiffMillis float64 `json:"diffMillis"`

	// LeftDirty and RightDirty report unsaved edits or format changes.
	LeftDirty  bool `json:"leftDirty"`
	RightDirty bool `json:"rightDirty"`

	// Constraints are the alignments and isolations this diff applied
	// (invalid ones dropped).
	Constraints ConstraintSet `json:"constraints"`
	// Moves are moved blocks as [leftLine, rightLine, count], 1-based.
	Moves [][3]int `json:"moves"`

	// FileType is the rule set in effect (rules.EverythingElse when no
	// type applies); FileTypeChosen is set when it was picked by hand
	// rather than by file name.
	FileType       string `json:"fileType"`
	FileTypeChosen bool   `json:"fileTypeChosen"`
	// TabWidth is the file type's tab width (0: the settings' width).
	TabWidth int `json:"tabWidth"`
	// Replacements are this comparison's replacements.
	Replacements []rules.Replacement `json:"replacements"`
	// Notice tells the user about something that happened, such as
	// constraints that couldn't be restored.
	Notice string `json:"notice,omitempty"`
}

// TextView is the payload for a text comparison tab: each side's text once,
// plus the diff.
type TextView struct {
	// ID identifies the comparison in later calls (Rediff, SaveText, …).
	// It is 0 for binary files, which can't be edited.
	ID    int      `json:"id"`
	Left  FileInfo `json:"left"`
	Right FileInfo `json:"right"`

	LeftLines  []string `json:"leftLines"`
	RightLines []string `json:"rightLines"`
	DiffData
	// Session is the named session the comparison is bound to (nil for an
	// auto-saved one); Filter and Minor are its saved view.
	Session *SessionInfo `json:"session,omitempty"`
	Filter  string       `json:"filter"`
	Minor   bool         `json:"minor"`
	// Bookmarks are the saved bookmarks, by current line numbers.
	Bookmarks []BookmarkSpec `json:"bookmarks"`
}

// loadSide loads one side of a comparison. force, when not nil, decodes
// with that encoding instead of detecting one. A file that a converter in
// the settings handles is turned into text first; its name is returned.
func loadSide(side, p string, st settings.Settings, force *textio.Encoding) (*textio.File, string, error) {
	fallback, err := textio.ParseEncoding(st.Fallback)
	if err != nil {
		fallback = textio.Windows1252
	}
	if ft := rules.MatchType(st.FileTypes, p); ft != nil && ft.Encoding != "" {
		if e, err := textio.ParseEncoding(ft.Encoding); err == nil {
			fallback = e
		}
	}
	fi, err := os.Stat(p)
	if err != nil {
		return nil, "", describe(side, p, err)
	}
	if fi.IsDir() {
		return nil, "", fmt.Errorf("%s: %s is a folder", side, p)
	}
	opts := textio.Options{Fallback: fallback}
	if force != nil {
		opts.Force, opts.Encoding = true, *force
	}
	if c := convert.Match(st.Converters, p); c != nil {
		f, err := convertFile(*c, p, fi, opts)
		if err != nil {
			return nil, "", fmt.Errorf("%s: %w", side, err)
		}
		return f, c.Name, nil
	}
	f, err := textio.LoadWith(p, opts)
	if err != nil {
		return nil, "", describe(side, p, err)
	}
	return f, "", nil
}

// convertFile runs a converter and decodes its output. The file keeps the
// original's path and time; its Data are the converter's output (what Save
// As writes). The original's bytes are read again where needed (see
// textCompare.orig).
func convertFile(c convert.Converter, p string, fi os.FileInfo, opts textio.Options) (*textio.File, error) {
	out, err := c.Run(context.Background(), p)
	if err != nil {
		return nil, err
	}
	f, err := textio.Decode(out, opts)
	if err != nil {
		return nil, fmt.Errorf("converter %s: %w", c.Name, err)
	}
	if f.Binary {
		return nil, fmt.Errorf("converter %s didn't produce text", c.Name)
	}
	f.Path, f.ModTime = p, fi.ModTime()
	return f, nil
}

// cmpRules are a comparison's own rules (kept with its alignments).
type cmpRules struct {
	// FileType is a rule set chosen by hand; "" picks one by file name.
	FileType     string
	Replacements []rules.Replacement
}

// ruleSet resolves the rules that apply to a pair of files.
func ruleSet(st settings.Settings, left, right string, r cmpRules) (rs rules.RuleSet, ft *rules.FileType) {
	switch {
	case r.FileType == rules.EverythingElse:
	case r.FileType != "":
		ft = rules.FindType(st.FileTypes, r.FileType)
	default:
		if ft = rules.MatchType(st.FileTypes, left); ft == nil {
			ft = rules.MatchType(st.FileTypes, right)
		}
	}
	rs.Options = st.Compare
	if ft != nil {
		rs.Grammar, rs.CommentsUnimportant = ft.Grammar, ft.CommentsUnimportant
		if ft.Compare != nil {
			rs.Options = *ft.Compare
		}
	}
	rs.Ignore, _ = rules.CompilePatterns(st.IgnorePatterns) // checked when saved
	rs.Replacements = r.Replacements
	return rs, ft
}

// BuildTextView loads two files and compares them with the given settings.
// The docs are nil for binary files.
func BuildTextView(leftPath, rightPath string, st settings.Settings) (v *TextView, left, right *editor.Doc, err error) {
	left, right, conv, err := loadPair(leftPath, rightPath, st)
	if err != nil || left == nil {
		return binaryView(leftPath, rightPath, st, err)
	}
	v, err = textView(left, right, st, ConstraintSet{}, cmpRules{})
	if err == nil {
		v.Left.Converter, v.Right.Converter = conv[0], conv[1]
	}
	return v, left, right, err
}

// loadPair loads both sides as editable docs; both are nil (and err nil)
// when either file is binary.
func loadPair(leftPath, rightPath string, st settings.Settings) (left, right *editor.Doc, conv [2]string, err error) {
	lf, lc, err := loadSide("left", leftPath, st, nil)
	if err != nil {
		return nil, nil, conv, err
	}
	rf, rc, err := loadSide("right", rightPath, st, nil)
	if err != nil {
		return nil, nil, conv, err
	}
	if lf.Binary || rf.Binary {
		return nil, nil, conv, nil
	}
	return editor.New(lf), editor.New(rf), [2]string{lc, rc}, nil
}

// binaryView describes two files at least one of which is binary (see
// BinaryCompare for their bytes).
func binaryView(leftPath, rightPath string, st settings.Settings, err error) (*TextView, *editor.Doc, *editor.Doc, error) {
	if err != nil {
		return nil, nil, nil, err
	}
	lf, err := textio.Load(leftPath)
	if err != nil {
		return nil, nil, nil, describe("left", leftPath, err)
	}
	rf, err := textio.Load(rightPath)
	if err != nil {
		return nil, nil, nil, describe("right", rightPath, err)
	}
	v := &TextView{Left: binaryInfo(lf), Right: binaryInfo(rf), LeftLines: []string{}, RightLines: []string{}}
	v.Rows, v.Spans, v.Hunks, v.Moves, v.Replacements = [][4]int{}, []RowSpans{}, [][3]int{}, [][3]int{}, []rules.Replacement{}
	v.Identical, v.Algorithm, v.FileType = bytes.Equal(lf.Data, rf.Data), st.Algorithm, rules.EverythingElse
	return v, nil, nil, nil
}

// textView builds the whole payload for two docs.
func textView(left, right *editor.Doc, st settings.Settings, cons ConstraintSet, r cmpRules) (*TextView, error) {
	d, err := diffDocs(left, right, st, cons, r)
	if err != nil {
		return nil, err
	}
	return &TextView{
		Left: docInfo(left), Right: docInfo(right),
		LeftLines: nonNil(left.Lines()), RightLines: nonNil(right.Lines()),
		DiffData: *d,
	}, nil
}

// diffDocs compares the current text of two docs with the given
// alignments and isolations (which must already be sanitized for them) and
// rules.
func diffDocs(left, right *editor.Doc, st settings.Settings, cons ConstraintSet, r cmpRules) (*DiffData, error) {
	lf, rf := left.File(), right.File()
	alg, err := diff.ParseAlgorithm(st.Algorithm)
	if err != nil {
		alg = diff.Histogram
	}
	start := time.Now()
	rs, ft := ruleSet(st, left.Path(), right.Path(), r)
	lin, err := rules.BuildInput(lf, &rs, rules.Left)
	if err != nil {
		return nil, err
	}
	rin, err := rules.BuildInput(rf, &rs, rules.Right)
	if err != nil {
		return nil, err
	}
	dc := cons.toDiff()
	// The app always uses the indent heuristic (git's default too); the CLI
	// keeps diff(1)'s output unless asked.
	ops, err := diff.Compare(lin, rin, diff.Options{Algorithm: alg, Constraints: dc, IndentHeuristic: true})
	if err != nil {
		return nil, err
	}
	var moves []diff.Move
	if st.DetectMoves {
		moves = diff.DetectMoves(ops, lin, rin)
	}
	rows := diff.AlignFull(ops, lf.Lines, rf.Lines, diff.AlignOptions{Constraints: dc, Moves: moves})
	if g, err := diff.ParseGranularity(st.Intraline); err == nil {
		diff.AddIntraline(rows, g)
	}
	hunks := diff.Hunks(rows)
	v := &DiffData{
		Algorithm:    alg.String(),
		DiffMillis:   float64(time.Since(start).Microseconds()) / 1000,
		Identical:    rules.SameContent(lin, rin),
		Rows:         make([][4]int, len(rows)),
		Spans:        []RowSpans{},
		Hunks:        make([][3]int, 0, len(hunks)),
		LeftDirty:    left.Dirty(),
		RightDirty:   right.Dirty(),
		Constraints:  cons.nonNil(),
		Moves:        make([][3]int, 0, len(moves)),
		FileType:     rules.EverythingElse,
		Replacements: r.Replacements,
	}
	if v.Replacements == nil {
		v.Replacements = []rules.Replacement{}
	}
	if ft != nil {
		v.FileType, v.TabWidth = ft.Name, ft.TabWidth
	}
	v.FileTypeChosen = r.FileType != ""
	for _, m := range moves {
		v.Moves = append(v.Moves, [3]int{m.Left + 1, m.Right + 1, m.Len})
	}
	for i, r := range rows {
		v.Rows[i][0] = int(r.Kind)
		if r.Left != nil {
			v.Rows[i][1] = r.Left.Num
		}
		if r.Right != nil {
			v.Rows[i][2] = r.Right.Num
		}
		if r.Unimportant {
			v.Rows[i][3] |= FlagUnimportant
		}
		if r.Moved {
			v.Rows[i][3] |= FlagMoved
		}
		if len(r.LeftSpans) > 0 || len(r.RightSpans) > 0 {
			rs := RowSpans{Row: i}
			if r.Left != nil {
				rs.Left = utf16Spans(r.Left.Text, r.LeftSpans)
			}
			if r.Right != nil {
				rs.Right = utf16Spans(r.Right.Text, r.RightSpans)
			}
			v.Spans = append(v.Spans, rs)
		}
	}
	for _, h := range hunks {
		u := 0
		if h.Unimportant {
			u = 1
		}
		v.Hunks = append(v.Hunks, [3]int{h.Start, h.End, u})
	}
	return v, nil
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// docInfo describes an editable side: the file as last loaded or saved,
// with the encoding and line endings it will be saved with.
func docInfo(d *editor.Doc) FileInfo {
	f := d.Saved()
	info := FileInfo{
		Path:    d.Path(),
		Name:    filepath.Base(d.Path()),
		Size:    int64(len(f.Data)),
		ModTime: f.ModTime.Format(time.RFC3339),
		Lines:   len(d.Lines()),
	}
	enc, bom := d.Encoding()
	eol, mixed := d.LineEnding()
	info.Encoding, info.BOM, info.LineEnding, info.Mixed = enc.String(), bom, eol.String(), mixed
	return info
}

func binaryInfo(f *textio.File) FileInfo {
	info := FileInfo{
		Path:    f.Path,
		Name:    filepath.Base(f.Path),
		Size:    int64(len(f.Data)),
		ModTime: f.ModTime.Format(time.RFC3339),
		Binary:  f.Binary,
	}
	if !f.Binary {
		eol, mixed := f.LineEnding()
		info.Encoding, info.BOM, info.LineEnding, info.Mixed, info.Lines = f.Encoding.String(), f.BOM, eol.String(), mixed, len(f.Lines)
	}
	return info
}

// utf16Spans converts UTF-8 byte spans into UTF-16 code-unit offsets.
// Characters outside the Basic Multilingual Plane (emoji, for example) take
// two UTF-16 units, so the offsets can differ from rune counts too.
func utf16Spans(text string, spans []diff.Span) [][2]int {
	if len(spans) == 0 {
		return nil
	}
	out := make([][2]int, 0, len(spans))
	byteOff, u16 := 0, 0
	advance := func(to int) int {
		for byteOff < to {
			r, size := utf8.DecodeRuneInString(text[byteOff:])
			byteOff += size
			if r >= 0x10000 {
				u16 += 2
			} else {
				u16++
			}
		}
		return u16
	}
	for _, sp := range spans {
		s := advance(sp.Start)
		e := advance(sp.End)
		out = append(out, [2]int{s, e})
	}
	return out
}
