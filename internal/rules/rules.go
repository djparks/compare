// Package rules turns compare options into diff inputs: a comparison key per
// line (what "equal" means) and which lines may be skipped.
//
// The original text is never changed; keys are only used for matching, so
// views still show (and save) the real text. Phase 7 adds per-file-type
// rules, grammar-based unimportance and replacements on top of this.
package rules

import (
	"strings"
	"unicode"

	"golang.org/x/text/cases"

	"compare/internal/diff"
	"compare/internal/textio"
)

// Options are the compare options. The zero value compares exactly, like
// diff(1) with no flags.
type Options struct {
	// IgnoreCase compares letters case-insensitively (Unicode case folding).
	IgnoreCase bool `json:"ignoreCase"`

	// IgnoreLeadingSpace ignores whitespace at the start of a line.
	IgnoreLeadingSpace bool `json:"ignoreLeadingSpace"`
	// IgnoreTrailingSpace ignores whitespace at the end of a line (diff -Z).
	IgnoreTrailingSpace bool `json:"ignoreTrailingSpace"`
	// IgnoreSpaceChange treats any run of whitespace as a single space and
	// ignores trailing whitespace (diff -b).
	IgnoreSpaceChange bool `json:"ignoreSpaceChange"`
	// IgnoreAllSpace ignores all whitespace (diff -w).
	IgnoreAllSpace bool `json:"ignoreAllSpace"`

	// IgnoreBlankLines lets lines that are empty or only whitespace be
	// added or removed without counting as a difference (diff -B).
	IgnoreBlankLines bool `json:"ignoreBlankLines"`

	// IgnoreLineEndings treats LF, CRLF and CR as equal, and a missing
	// newline at the end of the file as equal to a present one.
	IgnoreLineEndings bool `json:"ignoreLineEndings"`
}

// Input builds the diff input for a loaded text file with plain compare
// options.
func Input(f *textio.File, o Options) diff.Input {
	in, _ := BuildInput(f, &RuleSet{Options: o}, Left)
	return in
}

// Side is which side of a comparison a file is on (replacements differ).
type Side int

const (
	Left Side = iota
	Right
)

// BuildInput builds the diff input for one side under a rule set. Before
// the compare options apply, each line has its comments removed (when
// they're unimportant), the ignore patterns removed, and the replacements
// applied. A line that only held something removed (a comment, a
// timestamp) may be added or removed freely, like a blank line with
// IgnoreBlankLines. It reports a bad replacement.
func BuildInput(f *textio.File, rs *RuleSet, side Side) (diff.Input, error) {
	if len(rs.compiled) != len(rs.Replacements) {
		if err := rs.compile(); err != nil {
			return diff.Input{}, err
		}
	}
	o := rs.Options
	in := diff.Input{Keys: make([]string, len(f.Lines))}
	var fold cases.Caser
	if o.IgnoreCase {
		fold = cases.Fold()
	}
	text := f.Lines
	if rs.CommentsUnimportant {
		text, _ = StripComments(f.Lines, rs.Grammar)
	}
	for i, line := range text {
		removed := rs.CommentsUnimportant && len(line) != len(f.Lines[i])
		for _, re := range rs.Ignore {
			if nl := re.ReplaceAllString(line, ""); nl != line {
				line, removed = nl, true
			}
		}
		for k, pair := range rs.compiled {
			line = pair[side].ReplaceAllLiteralString(line, replaceToken(k))
		}
		k := Key(line, o, fold)
		if !o.IgnoreLineEndings && i < len(f.EOLs) {
			// Lines never contain '\n' (it's a terminator), so this suffix
			// can't collide with text.
			k += "\n" + f.EOLs[i].String()
		}
		in.Keys[i] = k

		// Blank lines are skippable with IgnoreBlankLines; so is a line
		// emptied by removing unimportant parts (it had something there).
		if (o.IgnoreBlankLines && isBlank(f.Lines[i])) || (removed && isBlank(line) && !isBlank(f.Lines[i])) {
			if in.Skip == nil {
				in.Skip = make([]bool, len(f.Lines))
			}
			in.Skip[i] = true
		}
	}
	return in, nil
}

// Key returns the comparison key for one line of text (without its line
// ending). fold is used when o.IgnoreCase is set; pass cases.Fold().
func Key(line string, o Options, fold cases.Caser) string {
	switch {
	case o.IgnoreAllSpace:
		line = strings.Map(func(r rune) rune {
			if unicode.IsSpace(r) {
				return -1
			}
			return r
		}, line)
	case o.IgnoreSpaceChange:
		line = collapseSpace(line)
		if o.IgnoreLeadingSpace {
			line = strings.TrimLeft(line, " ")
		}
	default:
		if o.IgnoreLeadingSpace {
			line = strings.TrimLeftFunc(line, unicode.IsSpace)
		}
		if o.IgnoreTrailingSpace {
			line = strings.TrimRightFunc(line, unicode.IsSpace)
		}
	}
	if o.IgnoreCase {
		line = fold.String(line)
	}
	return line
}

// collapseSpace replaces each run of whitespace with one space and drops
// trailing whitespace, like diff -b. Leading whitespace is kept (as one
// space): "  x" and "x" still differ, but "  x" and " x" don't.
func collapseSpace(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	space := false
	for _, r := range s {
		if unicode.IsSpace(r) {
			space = true
			continue
		}
		if space {
			b.WriteByte(' ')
			space = false
		}
		b.WriteRune(r)
	}
	return b.String()
}

func isBlank(s string) bool {
	return strings.TrimFunc(s, unicode.IsSpace) == ""
}

// SameContent reports whether two inputs are equal under their keys,
// ignoring skipped lines. It answers "are these files the same?" without
// running a diff.
func SameContent(a, b diff.Input) bool {
	next := func(in diff.Input, i int) int {
		for i < len(in.Keys) && in.Skip != nil && in.Skip[i] {
			i++
		}
		return i
	}
	i, j := next(a, 0), next(b, 0)
	for i < len(a.Keys) && j < len(b.Keys) {
		if a.Keys[i] != b.Keys[j] {
			return false
		}
		i, j = next(a, i+1), next(b, j+1)
	}
	return i == len(a.Keys) && j == len(b.Keys)
}
