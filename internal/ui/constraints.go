package ui

import (
	"fmt"

	"compare/internal/diff"
	"compare/internal/session"
)

// AnchorSpec is an alignment as the frontend sees it: lines Left[0]..Left[1]
// aligned with Right[0]..Right[1], 1-based and inclusive. One line on each
// side is a plain "Align With"; more is a block alignment.
type AnchorSpec struct {
	Left  [2]int `json:"left"`
	Right [2]int `json:"right"`
}

// IsolationSpec isolates lines Lines[0]..Lines[1] (1-based, inclusive) on
// Side ("left" or "right").
type IsolationSpec struct {
	Side  string `json:"side"`
	Lines [2]int `json:"lines"`
}

// ConstraintSet is a comparison's alignments and isolations. In each list,
// later entries are newer.
type ConstraintSet struct {
	Anchors    []AnchorSpec    `json:"anchors"`
	Isolations []IsolationSpec `json:"isolations"`
}

func (cs ConstraintSet) empty() bool { return len(cs.Anchors) == 0 && len(cs.Isolations) == 0 }

func (cs ConstraintSet) nonNil() ConstraintSet {
	if cs.Anchors == nil {
		cs.Anchors = []AnchorSpec{}
	}
	if cs.Isolations == nil {
		cs.Isolations = []IsolationSpec{}
	}
	return cs
}

func validRange(r [2]int, n int) bool { return r[0] >= 1 && r[0] <= r[1] && r[1] <= n }

func overlaps(a, b [2]int) bool { return a[0] <= b[1] && b[0] <= a[1] }

// anchorsConflict reports whether two alignments share a line or cross.
func anchorsConflict(a, b AnchorSpec) bool {
	if overlaps(a.Left, b.Left) || overlaps(a.Right, b.Right) {
		return true
	}
	return (a.Left[0] < b.Left[0]) != (a.Right[0] < b.Right[0])
}

// sanitize drops what can't apply to files of nLeft and nRight lines: out of
// range entries, and (newest wins) alignments that conflict with a newer one
// and isolations that touch an aligned line. The frontend already keeps its
// set consistent; this guards against stale or hand-made input.
func (cs ConstraintSet) sanitize(nLeft, nRight int) (out ConstraintSet, dropped int) {
	for i := len(cs.Anchors) - 1; i >= 0; i-- {
		an := cs.Anchors[i]
		ok := validRange(an.Left, nLeft) && validRange(an.Right, nRight)
		for _, kept := range out.Anchors {
			ok = ok && !anchorsConflict(an, kept)
		}
		if !ok {
			dropped++
			continue
		}
		out.Anchors = append([]AnchorSpec{an}, out.Anchors...)
	}
	for _, iso := range cs.Isolations {
		n, ok := nLeft, true
		switch iso.Side {
		case "left":
		case "right":
			n = nRight
		default:
			ok = false
		}
		ok = ok && validRange(iso.Lines, n)
		for _, an := range out.Anchors {
			r := an.Left
			if iso.Side == "right" {
				r = an.Right
			}
			ok = ok && !overlaps(r, iso.Lines)
		}
		if !ok {
			dropped++
			continue
		}
		out.Isolations = append(out.Isolations, iso)
	}
	return out.nonNil(), dropped
}

// toDiff converts to the engine's 0-based, half-open form (nil if empty).
func (cs ConstraintSet) toDiff() *diff.Constraints {
	if cs.empty() {
		return nil
	}
	c := &diff.Constraints{}
	for _, an := range cs.Anchors {
		c.Anchors = append(c.Anchors, diff.Anchor{
			Left: an.Left[0] - 1, LeftEnd: an.Left[1],
			Right: an.Right[0] - 1, RightEnd: an.Right[1],
		})
	}
	for _, iso := range cs.Isolations {
		side := diff.Left
		if iso.Side == "right" {
			side = diff.Right
		}
		c.Isolations = append(c.Isolations, diff.Isolation{Side: side, Start: iso.Lines[0] - 1, End: iso.Lines[1]})
	}
	return c
}

// refs turns the set into content references for storing.
func (cs ConstraintSet) refs(left, right []string) session.Constraints {
	var out session.Constraints
	ref := func(lines []string, r [2]int) session.Range { return session.RangeRef(lines, r[0]-1, r[1]-1) }
	for _, an := range cs.Anchors {
		out.Anchors = append(out.Anchors, session.Anchor{Left: ref(left, an.Left), Right: ref(right, an.Right)})
	}
	for _, iso := range cs.Isolations {
		lines := left
		if iso.Side == "right" {
			lines = right
		}
		out.Isolations = append(out.Isolations, session.Isolation{Side: iso.Side, Lines: ref(lines, iso.Lines)})
	}
	return out
}

// resolveConstraints finds stored constraints in the current lines. With
// swapped, they were stored for the pair the other way round. Lines that
// can't be found drop their constraint; dropped counts them.
func resolveConstraints(sc session.Constraints, left, right []string, swapped bool) (cs ConstraintSet, dropped int) {
	resolve := func(lines []string, r session.Range) ([2]int, bool) {
		f, l, ok := session.ResolveRange(lines, r)
		return [2]int{f + 1, l + 1}, ok
	}
	for _, an := range sc.Anchors {
		lr, rr := an.Left, an.Right
		if swapped {
			lr, rr = rr, lr
		}
		l, ok1 := resolve(left, lr)
		r, ok2 := resolve(right, rr)
		if !ok1 || !ok2 {
			dropped++
			continue
		}
		cs.Anchors = append(cs.Anchors, AnchorSpec{Left: l, Right: r})
	}
	for _, iso := range sc.Isolations {
		side := iso.Side
		if swapped {
			side = map[string]string{"left": "right", "right": "left"}[side]
		}
		lines := left
		if side == "right" {
			lines = right
		}
		r, ok := resolve(lines, iso.Lines)
		if !ok {
			dropped++
			continue
		}
		cs.Isolations = append(cs.Isolations, IsolationSpec{Side: side, Lines: r})
	}
	cs, more := cs.sanitize(len(left), len(right))
	return cs, dropped + more
}

// droppedNotice explains constraints that were lost.
func droppedNotice(n int, why string) string {
	if n == 0 {
		return ""
	}
	what := "An alignment or isolation"
	if n > 1 {
		what = fmt.Sprintf("%d alignments or isolations", n)
	}
	return fmt.Sprintf("%s %s and %s removed.", what, why, map[bool]string{true: "was", false: "were"}[n == 1])
}
