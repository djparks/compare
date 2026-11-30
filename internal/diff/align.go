package diff

import "fmt"

// RowKind classifies an aligned row.
type RowKind uint8

const (
	// RowSame means both sides hold equal lines.
	RowSame RowKind = iota
	// RowChanged means both sides hold a line, and they differ.
	RowChanged
	// RowLeftOnly means only the left side has a line; the right is filler.
	RowLeftOnly
	// RowRightOnly means only the right side has a line; the left is filler.
	RowRightOnly
)

var rowKindNames = [...]string{"same", "changed", "left-only", "right-only"}

func (k RowKind) String() string {
	if int(k) < len(rowKindNames) {
		return rowKindNames[k]
	}
	return fmt.Sprintf("RowKind(%d)", k)
}

// MarshalText encodes the kind as its name, so JSON output is readable.
func (k RowKind) MarshalText() ([]byte, error) { return []byte(k.String()), nil }

// UnmarshalText decodes a kind name.
func (k *RowKind) UnmarshalText(b []byte) error {
	for i, n := range rowKindNames {
		if n == string(b) {
			*k = RowKind(i)
			return nil
		}
	}
	return fmt.Errorf("diff: unknown row kind %q", b)
}

// Line is one line of a file as shown in the view.
type Line struct {
	Num  int    `json:"num"` // 1-based line number in its file
	Text string `json:"text"`
}

// AlignedRow is one visual row of a side-by-side view. A nil side is a
// filler row that keeps both panes in step.
type AlignedRow struct {
	Kind  RowKind `json:"kind"`
	Left  *Line   `json:"left"`
	Right *Line   `json:"right"`
	// Unimportant marks a difference that the compare options ignore: a
	// same row whose text differs (e.g. only in case or whitespace), or a
	// left-only/right-only row for a skipped line (e.g. a blank line). Views
	// show these muted, and difference navigation can skip them.
	Unimportant bool `json:"unimportant,omitempty"`
	// Moved marks a line that is part of a moved block (see DetectMoves):
	// deleted here and inserted, unchanged, elsewhere. Moved lines are
	// never paired, so the row is left-only or right-only.
	Moved bool `json:"moved,omitempty"`
	// LeftSpans and RightSpans mark the differing parts of each side's text
	// (see AddIntraline). Empty until filled.
	LeftSpans  []Span `json:"leftSpans,omitempty"`
	RightSpans []Span `json:"rightSpans,omitempty"`
}

// Align turns an edit script into aligned rows. left and right hold the
// display text (which may differ from the comparison keys given to Lines).
//
// Within each change run, deleted and inserted lines that resemble each
// other are paired as changed rows (see AlignOptions); the remainder becomes
// left-only or right-only rows.
func Align(ops []Op, left, right []string) []AlignedRow {
	return AlignFull(ops, left, right, AlignOptions{})
}

// AlignOptions control AlignFull.
type AlignOptions struct {
	// Constraints are the ones the edit script was computed with.
	Constraints *Constraints
	// Moves are moved blocks (from DetectMoves); their lines are marked
	// Moved and never paired.
	Moves []Move
	// InOrder pairs the lines of a change run first-to-first instead of by
	// similarity.
	InOrder bool
}

// AlignWith is Align for an edit script produced by Compare (or LinesWith)
// with the same constraints:
//   - an anchored pair of different lines becomes one changed row, and no
//     pairing crosses it;
//   - isolated lines are never paired, so each gets a left-only or
//     right-only row;
//   - Minor (skipped) lines are never paired and are marked Unimportant.
//
// Rows always keep both sides in line order. When a run has unpaired lines,
// left-only rows come before right-only rows, as in Beyond Compare.
func AlignWith(ops []Op, left, right []string, c *Constraints) []AlignedRow {
	return AlignFull(ops, left, right, AlignOptions{Constraints: c})
}

// AlignFull is AlignWith with moved blocks and a choice of pairing.
func AlignFull(ops []Op, left, right []string, o AlignOptions) []AlignedRow {
	c := o.Constraints
	a := aligner{left: left, right: right, rows: make([]AlignedRow, 0, len(ops)), inOrder: o.InOrder}
	a.movedLeft, a.movedRight = moveMasks(o.Moves, len(left), len(right))
	// Block anchors' edges: a change run must not continue across one, or a
	// line outside a block could be paired with one inside it.
	var edges [][2]int
	if !c.IsZero() {
		a.isoLeft = c.isolationMask(Left, len(left))
		a.isoRight = c.isolationMask(Right, len(right))
		a.anchored = make(map[int]int, len(c.Anchors))
		for _, an := range c.sortedAnchors() {
			if an.Single() {
				a.anchored[an.Left] = an.Right
				continue
			}
			le, re := an.Ends()
			edges = append(edges, [2]int{an.Left, an.Right}, [2]int{le, re})
		}
	}

	var dels, ins []runLine // the change run being collected
	for i := 0; i < len(ops); i++ {
		op := ops[i]
		// Ops arrive segment by segment, and every op holds the position
		// reached on both sides, so the first op at or past both
		// coordinates of an edge is the first one beyond it.
		for len(edges) > 0 && op.A >= edges[0][0] && op.B >= edges[0][1] {
			a.run(dels, ins)
			dels, ins = dels[:0], ins[:0]
			edges = edges[1:]
		}
		switch {
		case op.Kind == OpEqual:
			a.run(dels, ins)
			dels, ins = dels[:0], ins[:0]
			a.emit(RowSame, op.A, op.B, a.left[op.A] != a.right[op.B])
		case op.Kind == OpDelete && a.isAnchorPair(ops, i):
			a.run(dels, ins)
			dels, ins = dels[:0], ins[:0]
			a.emit(RowChanged, op.A, ops[i+1].B, false)
			i++ // the anchored insert is consumed too
		case op.Kind == OpDelete:
			mv := a.isolated(a.movedLeft, op.A)
			dels = append(dels, runLine{op.A, op.Minor || mv || a.isolated(a.isoLeft, op.A), op.Minor, mv})
		default:
			mv := a.isolated(a.movedRight, op.B)
			ins = append(ins, runLine{op.B, op.Minor || mv || a.isolated(a.isoRight, op.B), op.Minor, mv})
		}
	}
	a.run(dels, ins)
	return a.rows
}

// runLine is one deleted or inserted line in a change run.
type runLine struct {
	line   int
	noPair bool // isolated, minor or moved: must get its own row
	minor  bool
	moved  bool
}

type aligner struct {
	left, right           []string
	rows                  []AlignedRow
	isoLeft, isoRight     []bool      // nil when nothing is isolated on that side
	movedLeft, movedRight []bool      // nil when nothing moved
	anchored              map[int]int // left line -> right line
	inOrder               bool
}

func (a *aligner) isolated(mask []bool, line int) bool {
	return mask != nil && mask[line]
}

func (a *aligner) isAnchorPair(ops []Op, i int) bool {
	r, ok := a.anchored[ops[i].A]
	return ok && i+1 < len(ops) && ops[i+1].Kind == OpInsert && ops[i+1].B == r
}

// emit appends a row; -1 means filler on that side.
func (a *aligner) emit(kind RowKind, l, r int, unimportant bool) {
	row := AlignedRow{Kind: kind, Unimportant: unimportant}
	if l >= 0 {
		row.Left = &Line{Num: l + 1, Text: a.left[l]}
	}
	if r >= 0 {
		row.Right = &Line{Num: r + 1, Text: a.right[r]}
	}
	a.rows = append(a.rows, row)
}

// run emits the rows for one run of deleted (left) and inserted (right)
// lines, pairing them by similarity (or in order).
func (a *aligner) run(dels, ins []runLine) {
	var pairs [][2]int
	if a.inOrder {
		pairs = pairInOrder(dels, ins)
	} else {
		pairs = pairSimilar(dels, ins, a.left, a.right)
	}
	// Walk both lists; before each pair, flush the unpaired lines that come
	// before it on each side. This keeps both sides in order for any
	// order-preserving pairing.
	i, j := 0, 0
	flush := func(toI, toJ int) {
		for ; i < toI; i++ {
			a.emit(RowLeftOnly, dels[i].line, -1, dels[i].minor)
			a.rows[len(a.rows)-1].Moved = dels[i].moved
		}
		for ; j < toJ; j++ {
			a.emit(RowRightOnly, -1, ins[j].line, ins[j].minor)
			a.rows[len(a.rows)-1].Moved = ins[j].moved
		}
	}
	for _, p := range pairs {
		flush(p[0], p[1])
		a.emit(RowChanged, dels[i].line, ins[j].line, false)
		i, j = i+1, j+1
	}
	flush(len(dels), len(ins))
}

// pairInOrder decides which deleted and inserted lines in a change run share
// a row. It returns index pairs into dels and ins, increasing on both sides.
// Lines marked noPair are skipped; the rest are paired first-to-first.
//
// It is the AlignOptions.InOrder pairing, and pairSimilar's fallback for
// very large runs.
func pairInOrder(dels, ins []runLine) [][2]int {
	var pairs [][2]int
	i, j := 0, 0
	for {
		for i < len(dels) && dels[i].noPair {
			i++
		}
		for j < len(ins) && ins[j].noPair {
			j++
		}
		if i >= len(dels) || j >= len(ins) {
			return pairs
		}
		pairs = append(pairs, [2]int{i, j})
		i, j = i+1, j+1
	}
}

// Identical reports whether an edit script contains no differences. Minor
// changes (skipped lines) don't count.
func Identical(ops []Op) bool {
	for _, op := range ops {
		if op.Kind != OpEqual && !op.Minor {
			return false
		}
	}
	return true
}
