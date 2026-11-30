package diff

import (
	"errors"
	"fmt"
	"sort"
)

// Side names one side of a comparison.
type Side uint8

const (
	Left Side = iota
	Right
)

func (s Side) String() string {
	if s == Left {
		return "left"
	}
	return "right"
}

// Anchor is Beyond Compare's "Align With". Line numbers are 0-based
// indexes.
//
// A single-line anchor (the default: LeftEnd and RightEnd zero) forces line
// Left and line Right onto the same row: a same row if they are equal,
// otherwise a changed row.
//
// A block anchor aligns lines [Left, LeftEnd) with [Right, RightEnd): the
// blocks start on the same row, and lines inside a block are only matched
// with lines inside the other block (by the normal diff). A block of one
// line against one line is a single-line anchor.
//
// Either way, lines before the anchor are only ever matched with lines
// before it on the other side, and likewise after it.
type Anchor struct {
	Left, Right       int
	LeftEnd, RightEnd int // exclusive ends; 0 means one line
}

// Ends returns the exclusive end of the anchor on each side.
func (an Anchor) Ends() (left, right int) {
	left, right = an.LeftEnd, an.RightEnd
	if left == 0 {
		left = an.Left + 1
	}
	if right == 0 {
		right = an.Right + 1
	}
	return left, right
}

// Single reports whether the anchor pairs exactly one line with one line.
func (an Anchor) Single() bool {
	l, r := an.Ends()
	return l == an.Left+1 && r == an.Right+1
}

// Isolation stops lines from being paired with anything (Beyond Compare's
// "Isolate"): each isolated line always gets its own left-only or right-only
// row, even if an equal line exists on the other side. Start and End are a
// half-open range of 0-based line indexes on Side.
type Isolation struct {
	Side       Side
	Start, End int
}

// Constraints are user-defined adjustments to how lines are matched. The zero
// value means "no constraints".
type Constraints struct {
	Anchors    []Anchor
	Isolations []Isolation
}

// Errors returned by Constraints.Validate. Use errors.Is to test for them.
var (
	ErrOutOfRange     = errors.New("line out of range")
	ErrAnchorsCross   = errors.New("anchors cross each other")
	ErrAnchorsOverlap = errors.New("anchors share a line")
	ErrAnchorIsolated = errors.New("line is both anchored and isolated")
	ErrEmptyIsolation = errors.New("empty isolation range")
	ErrEmptyAnchor    = errors.New("empty alignment block")
)

// IsZero reports whether c has no anchors and no isolations.
func (c *Constraints) IsZero() bool {
	return c == nil || (len(c.Anchors) == 0 && len(c.Isolations) == 0)
}

// Validate checks c against files with nLeft and nRight lines.
//
// Anchors may be given in any order, but they must not cross (if one anchor
// is below another on the left, it must also be below it on the right) and no
// two anchors may share a line. An anchored line can't also be isolated.
// Overlapping isolations are allowed.
func (c *Constraints) Validate(nLeft, nRight int) error {
	if c.IsZero() {
		return nil
	}
	for _, iso := range c.Isolations {
		n := nLeft
		if iso.Side == Right {
			n = nRight
		}
		if iso.Start >= iso.End {
			return fmt.Errorf("diff: %w: %s lines %d-%d", ErrEmptyIsolation, iso.Side, iso.Start+1, iso.End)
		}
		if iso.Start < 0 || iso.End > n {
			return fmt.Errorf("diff: %w: isolated %s lines %d-%d (file has %d)", ErrOutOfRange, iso.Side, iso.Start+1, iso.End, n)
		}
	}

	anchors := c.sortedAnchors()
	for i, an := range anchors {
		le, re := an.Ends()
		if le <= an.Left || re <= an.Right {
			return fmt.Errorf("diff: %w: left %d / right %d", ErrEmptyAnchor, an.Left+1, an.Right+1)
		}
		if an.Left < 0 || le > nLeft || an.Right < 0 || re > nRight {
			return fmt.Errorf("diff: %w: anchor left %d / right %d (files have %d / %d lines)",
				ErrOutOfRange, an.Left+1, an.Right+1, nLeft, nRight)
		}
		for l := an.Left; l < le; l++ {
			if c.isolated(Left, l) {
				return fmt.Errorf("diff: %w: anchor left %d / right %d", ErrAnchorIsolated, an.Left+1, an.Right+1)
			}
		}
		for r := an.Right; r < re; r++ {
			if c.isolated(Right, r) {
				return fmt.Errorf("diff: %w: anchor left %d / right %d", ErrAnchorIsolated, an.Left+1, an.Right+1)
			}
		}
		if i == 0 {
			continue
		}
		prev := anchors[i-1]
		ple, pre := prev.Ends()
		switch {
		case an.Right < prev.Right:
			return fmt.Errorf("diff: %w: left %d / right %d and left %d / right %d",
				ErrAnchorsCross, prev.Left+1, prev.Right+1, an.Left+1, an.Right+1)
		case an.Left < ple || an.Right < pre:
			return fmt.Errorf("diff: %w: left %d / right %d and left %d / right %d",
				ErrAnchorsOverlap, prev.Left+1, prev.Right+1, an.Left+1, an.Right+1)
		}
	}
	return nil
}

// sortedAnchors returns the anchors ordered by left line.
func (c *Constraints) sortedAnchors() []Anchor {
	if c == nil {
		return nil
	}
	out := append([]Anchor(nil), c.Anchors...)
	sort.Slice(out, func(i, j int) bool { return out[i].Left < out[j].Left })
	return out
}

func (c *Constraints) isolated(side Side, line int) bool {
	if c == nil {
		return false
	}
	for _, iso := range c.Isolations {
		if iso.Side == side && line >= iso.Start && line < iso.End {
			return true
		}
	}
	return false
}

// isolationMask returns, per line of the given side, whether it is isolated
// (nil when nothing is).
func (c *Constraints) isolationMask(side Side, n int) []bool {
	if c == nil {
		return nil
	}
	var mask []bool
	for _, iso := range c.Isolations {
		if iso.Side != side {
			continue
		}
		if mask == nil {
			mask = make([]bool, n)
		}
		for i := iso.Start; i < iso.End; i++ {
			mask[i] = true
		}
	}
	return mask
}

// LinesWith is Lines with constraints applied. It returns an error if the
// constraints are invalid for these inputs (see Constraints.Validate).
func LinesWith(a, b []string, c *Constraints) ([]Op, error) {
	return Compare(Input{Keys: a}, Input{Keys: b}, Options{Constraints: c})
}

// Options configure Compare. The zero value is a plain Myers diff.
type Options struct {
	Algorithm   Algorithm
	Constraints *Constraints // user alignments and isolations; may be nil
	// IndentHeuristic slides ambiguous runs of added or removed lines to
	// where they read best (git's --indent-heuristic; see slider.go). The
	// script is just as short, but no longer always what diff(1) prints.
	IndentHeuristic bool
}

// Input is one side of a comparison.
type Input struct {
	// Keys are the comparison keys, one per line (see Lines).
	Keys []string
	// Skip optionally marks lines that may be added or removed without
	// counting as a difference, such as blank lines when blank lines are
	// ignored. They are matched with each other where possible; otherwise
	// they come out as Minor deletions or insertions. Nil means none.
	Skip []bool
}

// Compare is the general entry point: Lines with a choice of algorithm,
// constraints and skippable lines. It returns an error if the constraints are invalid for these inputs
// (see Constraints.Validate) or a Skip mask has the wrong length.
//
// Anchors split the inputs into independent segments that are diffed
// separately, with the anchored pair between them. Isolated lines are given
// keys that match nothing, so they always come out as deletions or
// insertions; AlignWith then keeps them unpaired. An isolated line is never
// skipped.
func Compare(left, right Input, o Options) ([]Op, error) {
	c := o.Constraints
	a, b := left.Keys, right.Keys
	if err := c.Validate(len(a), len(b)); err != nil {
		return nil, err
	}
	for _, in := range []Input{left, right} {
		if in.Skip != nil && len(in.Skip) != len(in.Keys) {
			return nil, fmt.Errorf("diff: Skip has %d entries for %d lines", len(in.Skip), len(in.Keys))
		}
	}
	if c.IsZero() && !anyTrue(left.Skip) && !anyTrue(right.Skip) {
		ia, ib := intern(a, b)
		ops := diffIDs(ia, ib, o.Algorithm)
		if o.IndentHeuristic {
			ops = slideIndent(ops, a, b, nil, nil, nil, nil)
		}
		return ops, nil
	}

	ia, ib := intern(a, b)
	skipA, skipB := cloneMask(left.Skip, len(a)), cloneMask(right.Skip, len(b))
	// Interned ids are non-negative, so negative ids are guaranteed unique.
	next := -1
	for side, ids := range [2][]int{ia, ib} {
		skip := [2][]bool{skipA, skipB}[side]
		for i, iso := range c.isolationMask(Side(side), len(ids)) {
			if iso {
				ids[i] = next
				next--
				skip[i] = false
			}
		}
	}

	s := segmenter{alg: o.Algorithm, a: ia, b: ib, skipA: skipA, skipB: skipB, ops: make([]Op, 0, len(a)+len(b))}
	prevA, prevB := 0, 0
	for _, an := range c.sortedAnchors() {
		s.segment(prevA, an.Left, prevB, an.Right)
		le, re := an.Ends()
		switch {
		case !an.Single():
			s.segment(an.Left, le, an.Right, re) // the blocks only against each other
		case ia[an.Left] == ib[an.Right]:
			s.ops = append(s.ops, Op{Kind: OpEqual, A: an.Left, B: an.Right})
		default:
			// Kept adjacent and in this order; AlignWith recognizes the pair
			// by the anchored left line and puts both on one row.
			s.ops = append(s.ops, Op{Kind: OpDelete, A: an.Left, B: an.Right}, Op{Kind: OpInsert, A: an.Left + 1, B: an.Right})
		}
		prevA, prevB = le, re
	}
	s.segment(prevA, len(a), prevB, len(b))
	if o.IndentHeuristic {
		// Anchored and isolated lines stay where the constraints put them.
		fixedA, fixedB := c.isolationMask(Left, len(a)), c.isolationMask(Right, len(b))
		if fixedA == nil {
			fixedA = make([]bool, len(a))
		}
		if fixedB == nil {
			fixedB = make([]bool, len(b))
		}
		var anchors []Anchor
		if c != nil {
			anchors = c.Anchors
		}
		for _, an := range anchors {
			le, re := an.Ends()
			for i := an.Left; i < le; i++ {
				fixedA[i] = true
			}
			for j := an.Right; j < re; j++ {
				fixedB[j] = true
			}
		}
		s.ops = slideIndent(s.ops, a, b, fixedA, fixedB, skipA, skipB)
	}
	return s.ops, nil
}

func anyTrue(mask []bool) bool {
	for _, v := range mask {
		if v {
			return true
		}
	}
	return false
}

func cloneMask(mask []bool, n int) []bool {
	out := make([]bool, n)
	copy(out, mask)
	return out
}

// segmenter diffs ranges of interned lines and appends ops with absolute
// positions.
type segmenter struct {
	alg          Algorithm
	a, b         []int
	skipA, skipB []bool
	ops          []Op
}

// segment appends the ops for a[a0:a1] versus b[b0:b1].
func (s *segmenter) segment(a0, a1, b0, b1 int) {
	if !anyTrue(s.skipA[a0:a1]) && !anyTrue(s.skipB[b0:b1]) {
		s.appendShifted(diffIDs(s.a[a0:a1], s.b[b0:b1], s.alg), a0, b0, false)
		return
	}

	// Diff only the lines that matter, then weave the skipped lines back in
	// between them.
	keep := func(ids []int, skip []bool, lo, hi int) (idx, vals []int) {
		for i := lo; i < hi; i++ {
			if !skip[i] {
				idx = append(idx, i)
				vals = append(vals, ids[i])
			}
		}
		return idx, vals
	}
	fa, va := keep(s.a, s.skipA, a0, a1)
	fb, vb := keep(s.b, s.skipB, b0, b1)

	ca, cb := a0, b0 // next unconsumed line on each side
	// gap emits the skipped lines before toA and toB (all of them are
	// skipped). They're diffed against each other so equal ones (usually
	// two blank lines) still match; the rest become Minor changes.
	gap := func(toA, toB int) {
		if ca < toA || cb < toB {
			s.appendShifted(diffIDs(s.a[ca:toA], s.b[cb:toB], s.alg), ca, cb, true)
		}
		ca, cb = toA, toB
	}
	fops := diffIDs(va, vb, s.alg)
	for k, op := range fops {
		// At the start of a change block, weave in the skipped lines before
		// it on both sides at once, so blank lines in front of a change
		// still match each other instead of becoming one-sided rows.
		if op.Kind != OpEqual && (k == 0 || fops[k-1].Kind == OpEqual) {
			toA, toB := ca, cb
			var gotA, gotB bool
			for j := k; j < len(fops) && fops[j].Kind != OpEqual; j++ {
				if fops[j].Kind == OpDelete && !gotA {
					toA, gotA = fa[fops[j].A], true
				}
				if fops[j].Kind == OpInsert && !gotB {
					toB, gotB = fb[fops[j].B], true
				}
			}
			gap(toA, toB)
		}
		switch op.Kind {
		case OpEqual:
			gap(fa[op.A], fb[op.B])
			s.ops = append(s.ops, Op{Kind: OpEqual, A: ca, B: cb})
			ca, cb = ca+1, cb+1
		case OpDelete:
			gap(fa[op.A], cb)
			s.ops = append(s.ops, Op{Kind: OpDelete, A: ca, B: cb})
			ca++
		case OpInsert:
			gap(ca, fb[op.B])
			s.ops = append(s.ops, Op{Kind: OpInsert, A: ca, B: cb})
			cb++
		}
	}
	gap(a1, b1)
}

// appendShifted appends ops whose positions are relative to (a0, b0). With
// minor set, its insertions and deletions are marked Minor.
func (s *segmenter) appendShifted(ops []Op, a0, b0 int, minor bool) {
	for _, op := range ops {
		op.A += a0
		op.B += b0
		op.Minor = minor && op.Kind != OpEqual
		s.ops = append(s.ops, op)
	}
}
