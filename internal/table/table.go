// Package table compares delimited text tables (CSV, TSV): rows are paired
// by key columns (or, without keys, by a line diff of whole rows), and
// paired rows are compared cell by cell. Columns are matched by header name
// when the tables have headers, otherwise by position.
package table

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"golang.org/x/text/cases"

	"compare/internal/diff"
	"compare/internal/textio"
)

// Options control loading and matching.
type Options struct {
	// Delimiter is ",", "\t", ";" or "|"; "" detects it (tab for .tsv).
	Delimiter string `json:"delimiter"`
	// Header treats each table's first row as column names.
	Header bool `json:"header"`
	// Keys are the columns (by index into the combined columns) whose
	// values identify a row; none pairs rows by a diff of whole rows.
	Keys []int `json:"keys"`
	// IgnoreCase and TrimSpace control when two cells are equal.
	IgnoreCase bool `json:"ignoreCase"`
	TrimSpace  bool `json:"trimSpace"`
}

// DefaultOptions are used for a new table comparison.
func DefaultOptions() Options { return Options{Header: true, Keys: []int{}} }

// Table is a loaded table.
type Table struct {
	Header []string   `json:"header"` // nil without a header row
	Rows   [][]string `json:"rows"`
	// Delimiter is the one used (detected or given).
	Delimiter string `json:"delimiter"`
}

// MaxRows bounds a table, so a huge file can't exhaust memory.
const MaxRows = 500000

// Delimiters that can be detected or chosen.
var Delimiters = []string{",", "\t", ";", "|"}

// Load reads and parses a table file (any encoding textio detects).
func Load(path string, o Options, fallback textio.Encoding) (*Table, error) {
	f, err := textio.LoadWith(path, textio.Options{Fallback: fallback})
	if err != nil {
		return nil, err
	}
	if f.Binary {
		return nil, fmt.Errorf("%s isn't a text file", filepath.Base(path))
	}
	delim := o.Delimiter
	if delim == "" {
		delim = detect(path, f.Lines)
	}
	return Parse(strings.Join(f.Lines, "\n"), delim, o.Header)
}

// detect picks the delimiter: tab for .tsv/.tab, otherwise the candidate
// that splits the first lines into the most consistent number of fields.
func detect(path string, lines []string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".tsv", ".tab":
		return "\t"
	}
	sample := lines[:min(len(lines), 20)]
	best, bestScore := ",", -1
	for _, d := range Delimiters {
		counts := map[int]int{}
		for _, l := range sample {
			if l != "" {
				counts[strings.Count(l, d)]++
			}
		}
		// The most common count, if non-zero, weighted by how often it occurs.
		for n, k := range counts {
			if n > 0 && k*100+n > bestScore {
				best, bestScore = d, k*100+n
			}
		}
	}
	return best
}

// Parse parses table text.
func Parse(text, delim string, header bool) (*Table, error) {
	if len([]rune(delim)) != 1 {
		return nil, fmt.Errorf("the delimiter must be one character, not %q", delim)
	}
	r := csv.NewReader(bytes.NewReader([]byte(text)))
	r.Comma = []rune(delim)[0]
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	t := &Table{Rows: [][]string{}, Delimiter: delim}
	for {
		rec, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		if header && t.Header == nil {
			t.Header = rec
			continue
		}
		if len(t.Rows) >= MaxRows {
			return nil, fmt.Errorf("the table has more than %d rows", MaxRows)
		}
		t.Rows = append(t.Rows, rec)
	}
	if header && t.Header == nil {
		t.Header = []string{}
	}
	return t, nil
}

// Column is one column of the comparison: its name and where it is in each
// table (-1 when that table doesn't have it).
type Column struct {
	Name  string `json:"name"`
	Left  int    `json:"left"`
	Right int    `json:"right"`
}

// RowKind classifies a row pair.
type RowKind int

const (
	Same RowKind = iota
	Changed
	LeftOnly
	RightOnly
)

// Row is a pair of rows (either may be missing: -1).
type Row struct {
	Kind  RowKind `json:"kind"`
	Left  int     `json:"left"`
	Right int     `json:"right"`
	// Diff lists the columns (indexes into Result.Columns) whose cells
	// differ, for changed rows.
	Diff []int `json:"diff,omitempty"`
}

// Result is a table comparison.
type Result struct {
	Columns []Column `json:"columns"`
	Rows    []Row    `json:"rows"`
	// DuplicateKeys counts rows whose key repeats a row before them on the
	// same side; they're paired in order.
	DuplicateKeys int `json:"duplicateKeys"`
}

// Columns matches the two tables' columns: by name when both have headers
// (in left order, then the right's extra columns), otherwise by position.
func Columns(l, r *Table) []Column {
	var out []Column
	if l.Header != nil && r.Header != nil {
		used := make([]bool, len(r.Header))
		for i, name := range l.Header {
			c := Column{Name: name, Left: i, Right: -1}
			for j, rn := range r.Header {
				if !used[j] && rn == name {
					c.Right, used[j] = j, true
					break
				}
			}
			out = append(out, c)
		}
		for j, name := range r.Header {
			if !used[j] {
				out = append(out, Column{Name: name, Left: -1, Right: j})
			}
		}
		return out
	}
	n := max(width(l), width(r))
	for i := 0; i < n; i++ {
		out = append(out, Column{Name: columnName(i), Left: i, Right: i})
	}
	return out
}

func width(t *Table) int {
	n := len(t.Header)
	for _, r := range t.Rows {
		n = max(n, len(r))
	}
	return n
}

// columnName is a spreadsheet-style column name: A, B, …, Z, AA, AB, ….
func columnName(i int) string {
	name := ""
	for i++; i > 0; i = (i - 1) / 26 {
		name = string(rune('A'+(i-1)%26)) + name
	}
	return name
}

func cell(row []string, i int) string {
	if i < 0 || i >= len(row) {
		return ""
	}
	return row[i]
}

// Compare compares two loaded tables.
func Compare(l, r *Table, o Options) Result {
	res := Result{Columns: Columns(l, r)}
	fold := cases.Fold()
	norm := func(s string) string {
		if o.TrimSpace {
			s = strings.TrimSpace(s)
		}
		if o.IgnoreCase {
			s = fold.String(s)
		}
		return s
	}
	cellsDiffer := func(li, ri int) []int {
		var d []int
		for k, c := range res.Columns {
			if norm(cell(l.Rows[li], c.Left)) != norm(cell(r.Rows[ri], c.Right)) {
				d = append(d, k)
			}
		}
		return d
	}
	pair := func(li, ri int) Row {
		d := cellsDiffer(li, ri)
		if len(d) == 0 {
			return Row{Kind: Same, Left: li, Right: ri}
		}
		return Row{Kind: Changed, Left: li, Right: ri, Diff: d}
	}
	var keys []Column
	for _, k := range o.Keys {
		if k >= 0 && k < len(res.Columns) {
			keys = append(keys, res.Columns[k])
		}
	}
	if len(keys) == 0 {
		res.Rows = byDiff(l, r, res.Columns, norm, pair)
		return res
	}
	key := func(row []string, left bool) string {
		var b strings.Builder
		for _, c := range keys {
			i := c.Right
			if left {
				i = c.Left
			}
			b.WriteString(norm(cell(row, i)))
			b.WriteByte(0)
		}
		return b.String()
	}
	// Right rows by key, in order (duplicates pair in order).
	byKey := map[string][]int{}
	seen := map[string]bool{}
	for j, row := range r.Rows {
		k := key(row, false)
		if seen[k] {
			res.DuplicateKeys++
		}
		seen[k] = true
		byKey[k] = append(byKey[k], j)
	}
	// First pass: match every left row.
	match := make([]int, len(l.Rows))
	matchedR := make([]bool, len(r.Rows))
	seen = map[string]bool{}
	for i, row := range l.Rows {
		k := key(row, true)
		if seen[k] {
			res.DuplicateKeys++
		}
		seen[k] = true
		match[i] = -1
		if js := byKey[k]; len(js) > 0 {
			match[i], matchedR[js[0]] = js[0], true
			byKey[k] = js[1:]
		}
	}
	// Second pass: left order, with each unmatched right row placed before
	// the first pair that comes after it on the right.
	nextR := 0
	emitRightUpTo := func(j int) {
		for ; nextR < j; nextR++ {
			if !matchedR[nextR] {
				res.Rows = append(res.Rows, Row{Kind: RightOnly, Left: -1, Right: nextR})
			}
		}
	}
	for i := range l.Rows {
		j := match[i]
		if j < 0 {
			res.Rows = append(res.Rows, Row{Kind: LeftOnly, Left: i, Right: -1})
			continue
		}
		if j >= nextR {
			emitRightUpTo(j)
			nextR = j + 1
		}
		res.Rows = append(res.Rows, pair(i, j))
	}
	emitRightUpTo(len(r.Rows))
	return res
}

// byDiff pairs rows without keys: a line diff over whole rows (as
// normalized text), so inserted and deleted rows line up, and similar
// changed rows pair up.
func byDiff(l, r *Table, cols []Column, norm func(string) string, pair func(int, int) Row) []Row {
	text := func(t *Table, left bool) []string {
		out := make([]string, len(t.Rows))
		for i, row := range t.Rows {
			parts := make([]string, len(cols))
			for k, c := range cols {
				idx := c.Right
				if left {
					idx = c.Left
				}
				parts[k] = norm(cell(row, idx))
			}
			out[i] = strings.Join(parts, "\x1f")
		}
		return out
	}
	a, b := text(l, true), text(r, false)
	ops, _ := diff.Compare(diff.Input{Keys: a}, diff.Input{Keys: b}, diff.Options{Algorithm: diff.Histogram})
	aligned := diff.Align(ops, a, b)
	out := make([]Row, 0, len(aligned))
	for _, ar := range aligned {
		switch {
		case ar.Left != nil && ar.Right != nil:
			out = append(out, pair(ar.Left.Num-1, ar.Right.Num-1))
		case ar.Left != nil:
			out = append(out, Row{Kind: LeftOnly, Left: ar.Left.Num - 1, Right: -1})
		default:
			out = append(out, Row{Kind: RightOnly, Left: -1, Right: ar.Right.Num - 1})
		}
	}
	return out
}

// IsTable reports whether a file name looks like a table (CSV or TSV).
func IsTable(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".csv", ".tsv", ".tab":
		return true
	}
	return false
}
