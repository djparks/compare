// Package session remembers per-comparison state between runs. For now that
// is the user's alignments and isolations (Plan.md 4.8); Phase 8 adds full
// saved sessions on top of the same pieces.
//
// Lines are stored by content plus a hash of their neighbours, not only by
// number, so a constraint still finds its line after the file was edited
// elsewhere (lines inserted above it, say).
package session

import (
	"hash/fnv"

	"compare/internal/rules"
)

// contextLines is how many neighbours on each side go into a line's context
// hashes.
const contextLines = 2

// LineRef identifies a line by its text and surroundings.
type LineRef struct {
	// Line is the 0-based line number when the ref was made: a hint that
	// breaks ties between equally good matches.
	Line int    `json:"line"`
	Text string `json:"text"`
	// Before and After hash the contextLines lines above and below.
	Before uint64 `json:"before"`
	After  uint64 `json:"after"`
}

func hashLines(lines []string, from, to int) uint64 {
	h := fnv.New64a()
	for i := from; i < to; i++ {
		if i < 0 || i >= len(lines) {
			_, _ = h.Write([]byte{0xff}) // past the start or end of the file
			continue
		}
		_, _ = h.Write([]byte(lines[i]))
		_, _ = h.Write([]byte{'\n'})
	}
	return h.Sum64()
}

// Ref makes a reference to lines[i].
func Ref(lines []string, i int) LineRef {
	return LineRef{
		Line:   i,
		Text:   lines[i],
		Before: hashLines(lines, i-contextLines, i),
		After:  hashLines(lines, i+1, i+1+contextLines),
	}
}

// Resolve finds the line a ref points to in lines. Candidates must have the
// same text; the best has matching context on both sides, then one side,
// then the nearest to the old line number. A line whose context matches
// nowhere is accepted only if it is the only line with that text, so a
// common line ("}") isn't attached to an arbitrary copy.
func Resolve(lines []string, r LineRef) (int, bool) {
	best, bestScore, bestDist, candidates := -1, -1, 0, 0
	for i, l := range lines {
		if l != r.Text {
			continue
		}
		candidates++
		score := 0
		if hashLines(lines, i-contextLines, i) == r.Before {
			score++
		}
		if hashLines(lines, i+1, i+1+contextLines) == r.After {
			score++
		}
		dist := i - r.Line
		if dist < 0 {
			dist = -dist
		}
		if score > bestScore || (score == bestScore && dist < bestDist) {
			best, bestScore, bestDist = i, score, dist
		}
	}
	if best < 0 || (bestScore == 0 && candidates > 1) {
		return 0, false
	}
	return best, true
}

// Range is a run of lines [First, Last] (inclusive) stored as refs to its
// first and last line.
type Range struct {
	First LineRef `json:"first"`
	Last  LineRef `json:"last"`
}

// RangeRef makes a Range for lines [first, last] (0-based, inclusive).
func RangeRef(lines []string, first, last int) Range {
	return Range{First: Ref(lines, first), Last: Ref(lines, last)}
}

// ResolveRange finds a Range again; it fails if either end is lost or the
// ends come out in the wrong order.
func ResolveRange(lines []string, r Range) (first, last int, ok bool) {
	first, ok1 := Resolve(lines, r.First)
	last, ok2 := Resolve(lines, r.Last)
	if !ok1 || !ok2 || last < first {
		return 0, 0, false
	}
	return first, last, true
}

// Anchor is an alignment of left lines with right lines.
type Anchor struct {
	Left  Range `json:"left"`
	Right Range `json:"right"`
}

// Isolation is a run of isolated lines on one side ("left" or "right").
type Isolation struct {
	Side  string `json:"side"`
	Lines Range  `json:"lines"`
}

// Constraints are a comparison's alignments and isolations, by reference,
// plus its own rules: replacements and a chosen file type.
type Constraints struct {
	Anchors    []Anchor    `json:"anchors,omitempty"`
	Isolations []Isolation `json:"isolations,omitempty"`
	// Replacements apply to this pair of files only.
	Replacements []rules.Replacement `json:"replacements,omitempty"`
	// FileType is the rule set chosen by hand ("" when chosen by file name).
	FileType string `json:"fileType,omitempty"`
}

// IsZero reports whether c holds nothing.
func (c Constraints) IsZero() bool {
	return len(c.Anchors) == 0 && len(c.Isolations) == 0 && len(c.Replacements) == 0 && c.FileType == ""
}
