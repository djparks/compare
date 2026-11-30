package diff

import "strings"

// The indent heuristic (git's --indent-heuristic, from xdiff's
// xdl_change_compact, by Michael Haggerty) chooses where an ambiguous
// change goes.
//
// A run of deleted (or inserted) lines can often slide: when the line just
// above the run equals the run's last line, the run can move up by one and
// the edit script is just as short. Inserting a function between two
// others is the classic case: "}", "", "func b() {", … could be marked as
// added at several offsets, and only one of them reads naturally (the
// whole function plus its blank line). Each possible position is scored by
// how the lines around its two edges are indented and where the blank
// lines are, and the best one wins.

// Scoring constants, tuned by git on a corpus of real changes.
const (
	startOfFilePenalty              = 1
	endOfFilePenalty                = 21
	totalBlankWeight                = -30
	postBlankWeight                 = 6
	relativeIndentPenalty           = -4
	relativeIndentWithBlankPenalty  = 10
	relativeOutdentPenalty          = 24
	relativeOutdentWithBlankPenalty = 17
	relativeDedentPenalty           = 23
	relativeDedentWithBlankPenalty  = 17
	indentWeight                    = 60
	// maxSliding bounds how far a run is moved.
	maxSliding = 100
	maxBlanks  = 20
	maxIndent  = 200
)

// indentOf returns a line's indentation in columns (a tab advances to the
// next multiple of 8), or -1 for a blank line. Keys may end with "\n" plus
// a line-ending name (see rules.Input); that part is ignored.
func indentOf(key string) int {
	if i := strings.IndexByte(key, '\n'); i >= 0 {
		key = key[:i]
	}
	n := 0
	for i := 0; i < len(key); i++ {
		switch key[i] {
		case ' ':
			n++
		case '\t':
			n += 8 - n%8
		case '\r', '\f', '\v':
		default:
			return n
		}
		if n >= maxIndent {
			return maxIndent
		}
	}
	return -1
}

// splitMeasure describes the lines around a split point (the boundary
// before line split).
type splitMeasure struct {
	endOfFile  bool
	indent     int // of the line after the split; -1 if blank or none
	preBlank   int // blank lines just above the split
	preIndent  int // indent of the first non-blank line above; -1 if none
	postBlank  int // blank lines below the line after the split
	postIndent int // indent of the next non-blank line below that
}

func measureSplit(ind []int, split int) splitMeasure {
	var m splitMeasure
	if split >= len(ind) {
		m.endOfFile, m.indent = true, -1
	} else {
		m.indent = ind[split]
	}
	m.preIndent = -1
	for i := split - 1; i >= 0; i-- {
		if ind[i] != -1 {
			m.preIndent = ind[i]
			break
		}
		m.preBlank++
		if m.preBlank == maxBlanks {
			m.preIndent = 0
			break
		}
	}
	m.postIndent = -1
	for i := split + 1; i < len(ind); i++ {
		if ind[i] != -1 {
			m.postIndent = ind[i]
			break
		}
		m.postBlank++
		if m.postBlank == maxBlanks {
			m.postIndent = 0
			break
		}
	}
	return m
}

type splitScore struct{ effectiveIndent, penalty int }

func (s *splitScore) add(m splitMeasure) {
	if m.preIndent == -1 && m.preBlank == 0 {
		s.penalty += startOfFilePenalty
	}
	if m.endOfFile {
		s.penalty += endOfFilePenalty
	}
	postBlank := 0
	if m.indent == -1 {
		postBlank = 1 + m.postBlank
	}
	totalBlank := m.preBlank + postBlank
	s.penalty += totalBlankWeight*totalBlank + postBlankWeight*postBlank
	indent := m.indent
	if indent == -1 {
		indent = m.postIndent
	}
	anyBlanks := totalBlank != 0
	s.effectiveIndent += indent
	switch {
	case indent == -1, m.preIndent == -1, indent == m.preIndent:
	case indent > m.preIndent:
		s.penalty += pick(anyBlanks, relativeIndentWithBlankPenalty, relativeIndentPenalty)
	case m.postIndent != -1 && m.postIndent > indent:
		s.penalty += pick(anyBlanks, relativeOutdentWithBlankPenalty, relativeOutdentPenalty)
	default:
		s.penalty += pick(anyBlanks, relativeDedentWithBlankPenalty, relativeDedentPenalty)
	}
}

func pick(c bool, a, b int) int {
	if c {
		return a
	}
	return b
}

// cmp is negative when s is better than t.
func (s splitScore) cmp(t splitScore) int {
	ci := 0
	switch {
	case s.effectiveIndent > t.effectiveIndent:
		ci = 1
	case s.effectiveIndent < t.effectiveIndent:
		ci = -1
	}
	return indentWeight*ci + (s.penalty - t.penalty)
}

// slideIndent moves each slidable run of deletions or insertions in ops to
// the position the indent heuristic prefers. Runs next to changes on the
// other side don't move, and neither do lines marked in fixedA/fixedB
// (anchored and isolated lines, which stay where the constraints put
// them). A run may include minor (skipped) lines: sliding only swaps lines
// with equal keys, and skipA/skipB (nil for none) give each line its Minor
// flag again afterwards. The script stays equally short and valid.
func slideIndent(ops []Op, a, b []string, fixedA, fixedB, skipA, skipB []bool) []Op {
	var indA, indB []int
	for i := 0; i < len(ops); {
		k := ops[i].Kind
		if k == OpEqual {
			i++
			continue
		}
		j := i
		for j < len(ops) && ops[j].Kind == k {
			j++
		}
		// Only a run of one kind between equal lines (or the file's
		// edges) can slide on its own.
		if (i > 0 && ops[i-1].Kind != OpEqual) || (j < len(ops) && ops[j].Kind != OpEqual) {
			i = j
			continue
		}
		if k == OpDelete {
			if indA == nil {
				indA = indents(a)
			}
			slideRun(ops, i, j, a, indA, fixedA, fixedB, skipA, true)
		} else {
			if indB == nil {
				indB = indents(b)
			}
			slideRun(ops, i, j, b, indB, fixedB, fixedA, skipB, false)
		}
		i = j
	}
	return ops
}

func indents(lines []string) []int {
	out := make([]int, len(lines))
	for i, l := range lines {
		out[i] = indentOf(l)
	}
	return out
}

// slideRun considers the run ops[i:j] (all deletions when del, else all
// insertions) and rewrites ops in place if a better position exists. lines,
// ind and fixed belong to the run's side; other is the opposite side's
// fixed mask; skip marks the run side's skipped (minor) lines.
func slideRun(ops []Op, i, j int, lines []string, ind []int, fixed, other, skip []bool, del bool) {
	line := func(op Op) int {
		if del {
			return op.A
		}
		return op.B
	}
	otherLine := func(op Op) int {
		if del {
			return op.B
		}
		return op.A
	}
	isFixed := func(mask []bool, n int) bool { return mask != nil && n >= 0 && n < len(mask) && mask[n] }
	s, e := line(ops[i]), line(ops[j-1])+1 // the run's lines [s, e)
	n := e - s
	// How far up: each step swaps the equal line above the run with the
	// run's last line (which becomes an equal line), so those must be
	// equal and both free to move.
	up := 0
	for up < maxSliding && i-1-up >= 0 && ops[i-1-up].Kind == OpEqual {
		eq := ops[i-1-up]
		if lines[s-1-up] != lines[e-1-up] || isFixed(fixed, line(eq)) || isFixed(other, otherLine(eq)) || isFixed(fixed, e-1-up) {
			break
		}
		up++
	}
	down := 0
	for down < maxSliding && j+down < len(ops) && ops[j+down].Kind == OpEqual {
		eq := ops[j+down]
		if lines[e+down] != lines[s+down] || isFixed(fixed, line(eq)) || isFixed(other, otherLine(eq)) || isFixed(fixed, s+down) {
			break
		}
		down++
	}
	if up == 0 && down == 0 {
		return
	}
	best, bestShift := splitScore{}, 0
	found := false
	for t := -up; t <= down; t++ {
		var sc splitScore
		sc.add(measureSplit(ind, e+t))
		sc.add(measureSplit(ind, s+t))
		// Later positions win ties, as in git.
		if !found || sc.cmp(best) <= 0 {
			best, bestShift, found = sc, t, true
		}
	}
	if bestShift == 0 {
		return
	}
	// Rewrite the equal lines around the run and the run itself. The
	// region starts at the first equal line that took part.
	from := i - up
	to := j + down
	first := ops[from]
	sideStart := line(first)       // first line of the region on the run's side
	otherStart := otherLine(first) // position on the other side
	ns := s + bestShift
	k := from
	for x := sideStart; x < ns; x++ { // equal lines above the run
		ops[k] = mkOp(OpEqual, x, otherStart+(x-sideStart), del)
		k++
	}
	runOther := otherStart + (ns - sideStart)
	for x := ns; x < ns+n; x++ {
		kind := OpInsert
		if del {
			kind = OpDelete
		}
		ops[k] = mkOp(kind, x, runOther, del)
		ops[k].Minor = skip != nil && skip[x]
		k++
	}
	for x := ns + n; k < to; x++ { // equal lines below the run
		ops[k] = mkOp(OpEqual, x, runOther+(x-(ns+n)), del)
		k++
	}
}

// mkOp builds an op from a line on the run's side and a position on the
// other side.
func mkOp(kind OpKind, side, other int, del bool) Op {
	if del {
		return Op{Kind: kind, A: side, B: other}
	}
	return Op{Kind: kind, A: other, B: side}
}
