package diff

import (
	"fmt"
	"unicode"
	"unicode/utf8"
)

// Span is a half-open range of byte offsets into a line's text.
//
// Offsets are UTF-8 byte offsets, as Go strings use. A JavaScript view needs
// UTF-16 offsets instead; convert at the view boundary.
type Span struct {
	Start int `json:"start"`
	End   int `json:"end"`
}

// Granularity selects the unit an intra-line diff works in.
type Granularity uint8

const (
	// Words compares runs of letters, digits and underscores, runs of
	// whitespace, and single punctuation characters. Usually best for code
	// and prose.
	Words Granularity = iota
	// Chars compares individual characters (runes).
	Chars
)

var granularityNames = [...]string{"word", "char"}

func (g Granularity) String() string {
	if int(g) < len(granularityNames) {
		return granularityNames[g]
	}
	return fmt.Sprintf("Granularity(%d)", g)
}

// ParseGranularity returns the granularity named "word" or "char".
func ParseGranularity(name string) (Granularity, error) {
	for i, n := range granularityNames {
		if n == name {
			return Granularity(i), nil
		}
	}
	return 0, fmt.Errorf("diff: unknown granularity %q (want word or char)", name)
}

// maxIntralineBytes caps the work per line pair. Longer pairs (minified
// files, data dumps) are highlighted as whole lines, keeping each row cheap.
const maxIntralineBytes = 10000

// maxIntralineTokens caps the token count for the same reason (Myers is
// O(N·D) and a character diff of two long, unrelated lines is the worst case).
const maxIntralineTokens = 2000

// Intraline returns the parts of left and right that differ, as sorted,
// non-overlapping spans. Equal strings give no spans.
//
// Changed parts separated only by whitespace are merged into one span, so
// "a b c" versus "x y z" highlights the whole text rather than three words.
func Intraline(left, right string, g Granularity) (l, r []Span) {
	if left == right {
		return nil, nil
	}
	whole := func(s string) []Span {
		if s == "" {
			return nil
		}
		return []Span{{0, len(s)}}
	}
	if len(left)+len(right) > maxIntralineBytes {
		return whole(left), whole(right)
	}
	ta, oa := tokenize(left, g)
	tb, ob := tokenize(right, g)
	if len(ta)+len(tb) > maxIntralineTokens {
		return whole(left), whole(right)
	}

	for _, op := range Lines(ta, tb) {
		switch op.Kind {
		case OpDelete:
			l = addSpan(l, oa[op.A], oa[op.A+1], left)
		case OpInsert:
			r = addSpan(r, ob[op.B], ob[op.B+1], right)
		}
	}
	return l, r
}

// addSpan appends [start, end), merging it into the previous span when only
// whitespace separates them.
func addSpan(spans []Span, start, end int, text string) []Span {
	if n := len(spans); n > 0 && onlySpace(text[spans[n-1].End:start]) {
		spans[n-1].End = end
		return spans
	}
	return append(spans, Span{start, end})
}

func onlySpace(s string) bool {
	for _, r := range s {
		if !unicode.IsSpace(r) {
			return false
		}
	}
	return true
}

// tokenize splits s into tokens and returns them with their byte offsets;
// offsets has one extra entry, len(s), so token i is s[offsets[i]:offsets[i+1]].
func tokenize(s string, g Granularity) (tokens []string, offsets []int) {
	class := func(r rune) int {
		switch {
		case r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r):
			return 1
		case unicode.IsSpace(r):
			return 2
		}
		return 0 // punctuation and symbols: one token each
	}
	for i := 0; i < len(s); {
		start := i
		r, size := utf8.DecodeRuneInString(s[i:])
		i += size
		if g == Words {
			if c := class(r); c != 0 {
				for i < len(s) {
					r2, size2 := utf8.DecodeRuneInString(s[i:])
					if class(r2) != c {
						break
					}
					i += size2
				}
			}
		}
		tokens = append(tokens, s[start:i])
		offsets = append(offsets, start)
	}
	return tokens, append(offsets, len(s))
}

// AddIntraline fills LeftSpans and RightSpans for every row that has text on
// both sides that differs: changed rows, and same rows whose text differs
// only in ways the compare options ignore.
func AddIntraline(rows []AlignedRow, g Granularity) {
	for i := range rows {
		row := &rows[i]
		if row.Left == nil || row.Right == nil || row.Left.Text == row.Right.Text {
			continue
		}
		row.LeftSpans, row.RightSpans = Intraline(row.Left.Text, row.Right.Text, g)
	}
}
