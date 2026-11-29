// Package diff computes line-level differences between two texts and turns
// them into aligned rows suitable for a side-by-side view.
//
// The algorithm is Myers' O(ND) diff in its linear-space form (Eugene Myers,
// "An O(ND) Difference Algorithm and Its Variations", 1986, section 4b).
// Diffs can be constrained with anchors (Align With) and isolations
// (Isolate); see Constraints.
package diff

// OpKind is the kind of a single edit operation.
type OpKind uint8

const (
	// OpEqual means the line is present on both sides.
	OpEqual OpKind = iota
	// OpDelete means the line is only on the left (A) side.
	OpDelete
	// OpInsert means the line is only on the right (B) side.
	OpInsert
)

func (k OpKind) String() string {
	switch k {
	case OpEqual:
		return "equal"
	case OpDelete:
		return "delete"
	case OpInsert:
		return "insert"
	}
	return "unknown"
}

// Op is a single line edit. A and B are 0-based line indexes into the left
// and right inputs. For OpDelete only A is meaningful and for OpInsert only B
// is meaningful, but both always hold the position reached on each side, so
// callers can compute hunk headers without extra bookkeeping.
type Op struct {
	Kind OpKind
	A, B int
	// Minor marks a deletion or insertion of a skipped line (see
	// Input.Skip): shown, but not counted as a difference.
	Minor bool
}

// Lines returns the edit script that turns a into b. Lines are compared with
// ==, so callers control what "equal" means by choosing the keys (for
// example, case-folded or whitespace-trimmed text).
//
// The script is minimal (fewest deletions plus insertions). Within each run
// of changes, all deletions come before all insertions, matching diff -u.
func Lines(a, b []string) []Op {
	ia, ib := intern(a, b)
	return diffIDs(ia, ib, Myers)
}

// intern maps each distinct line to a small non-negative integer so the
// inner loops compare ints instead of strings.
func intern(a, b []string) ([]int, []int) {
	ids := make(map[string]int, len(a))
	conv := func(lines []string) []int {
		out := make([]int, len(lines))
		for i, s := range lines {
			id, ok := ids[s]
			if !ok {
				id = len(ids)
				ids[s] = id
			}
			out[i] = id
		}
		return out
	}
	return conv(a), conv(b)
}

// diffIDs diffs two interned sequences and returns a normalized script with
// positions relative to the start of a and b.
func diffIDs(a, b []int, alg Algorithm) []Op {
	d := &differ{a: a, b: b, ops: make([]Op, 0, len(a)+len(b))}
	if alg == Histogram {
		d.histogram(0, len(a), 0, len(b), 0)
	} else {
		d.compare(0, len(a), 0, len(b))
	}
	return normalize(d.ops)
}

// differ holds the state for one linear-space Myers run. Memory use is
// O(N+M): the output plus two frontier vectors that are reused across the
// recursion.
type differ struct {
	a, b []int
	ops  []Op
	v    []int       // scratch for bisect: forward and reverse frontiers
	hist *histTables // scratch for histogram, allocated on first use
}

// compare appends the ops for a[a0:a1] versus b[b0:b1].
func (d *differ) compare(a0, a1, b0, b1 int) {
	// Common prefix and suffix are cheap to peel off and keep the
	// expensive search proportional to the changed region.
	for a0 < a1 && b0 < b1 && d.a[a0] == d.b[b0] {
		d.ops = append(d.ops, Op{Kind: OpEqual, A: a0, B: b0})
		a0++
		b0++
	}
	suffix := 0
	for a1-suffix > a0 && b1-suffix > b0 && d.a[a1-1-suffix] == d.b[b1-1-suffix] {
		suffix++
	}
	a1 -= suffix
	b1 -= suffix

	switch {
	case a0 == a1:
		for j := b0; j < b1; j++ {
			d.ops = append(d.ops, Op{Kind: OpInsert, A: a0, B: j})
		}
	case b0 == b1:
		for i := a0; i < a1; i++ {
			d.ops = append(d.ops, Op{Kind: OpDelete, A: i, B: b0})
		}
	default:
		if x, y, ok := d.bisect(a0, a1, b0, b1); ok {
			d.compare(a0, x, b0, y)
			d.compare(x, a1, y, b1)
			break
		}
		// No common line at all: replacing everything is the minimal script.
		for i := a0; i < a1; i++ {
			d.ops = append(d.ops, Op{Kind: OpDelete, A: i, B: b0})
		}
		for j := b0; j < b1; j++ {
			d.ops = append(d.ops, Op{Kind: OpInsert, A: a1, B: j})
		}
	}

	for i := 0; i < suffix; i++ {
		d.ops = append(d.ops, Op{Kind: OpEqual, A: a1 + i, B: b1 + i})
	}
}

// bisect finds a point (x, y) on an optimal edit path through
// a[a0:a1] × b[b0:b1] by running the greedy search forward from the start
// and backward from the end until the two frontiers overlap (the "middle
// snake"). Splitting there and recursing keeps the result minimal while
// using linear space.
//
// The caller guarantees both ranges are non-empty and that the first and
// last elements differ (prefix and suffix are trimmed), which ensures the
// split point is strictly inside the rectangle so recursion terminates.
//
// ok is false when the ranges share no line at all. The edit distance is
// then n+m, which the search would only reach in a round it never runs; the
// caller handles that case directly.
func (d *differ) bisect(a0, a1, b0, b1 int) (x, y int, ok bool) {
	a, b := d.a[a0:a1], d.b[b0:b1]
	n, m := len(a), len(b)
	maxD := (n + m + 1) / 2
	vOff := maxD
	vLen := 2*maxD + 2

	if cap(d.v) < 2*vLen {
		d.v = make([]int, 2*vLen)
	}
	v1, v2 := d.v[:vLen], d.v[vLen:2*vLen]
	for i := range v1 {
		v1[i], v2[i] = -1, -1
	}
	v1[vOff+1], v2[vOff+1] = 0, 0

	delta := n - m
	// With an odd delta the forward search detects the overlap; with an
	// even delta the reverse search does.
	front := delta%2 != 0
	// k1start/k1end (k2start/k2end) trim diagonals that have run off the
	// edge of the grid, so later rounds skip them.
	var k1start, k1end, k2start, k2end int

	for step := 0; step < maxD; step++ {
		// Forward search: furthest-reaching paths from the top-left.
		for k1 := -step + k1start; k1 <= step-k1end; k1 += 2 {
			k1off := vOff + k1
			var x1 int
			if k1 == -step || (k1 != step && v1[k1off-1] < v1[k1off+1]) {
				x1 = v1[k1off+1] // move down (insert)
			} else {
				x1 = v1[k1off-1] + 1 // move right (delete)
			}
			y1 := x1 - k1
			for x1 < n && y1 < m && a[x1] == b[y1] {
				x1++
				y1++
			}
			v1[k1off] = x1
			switch {
			case x1 > n:
				k1end += 2 // ran off the right edge
			case y1 > m:
				k1start += 2 // ran off the bottom edge
			case front:
				k2off := vOff + delta - k1
				if k2off >= 0 && k2off < vLen && v2[k2off] != -1 {
					// Mirror the reverse frontier into forward coordinates.
					if x2 := n - v2[k2off]; x1 >= x2 {
						return a0 + x1, b0 + y1, true
					}
				}
			}
		}

		// Reverse search: furthest-reaching paths from the bottom-right,
		// in coordinates measured from the end of each sequence.
		for k2 := -step + k2start; k2 <= step-k2end; k2 += 2 {
			k2off := vOff + k2
			var x2 int
			if k2 == -step || (k2 != step && v2[k2off-1] < v2[k2off+1]) {
				x2 = v2[k2off+1]
			} else {
				x2 = v2[k2off-1] + 1
			}
			y2 := x2 - k2
			for x2 < n && y2 < m && a[n-x2-1] == b[m-y2-1] {
				x2++
				y2++
			}
			v2[k2off] = x2
			switch {
			case x2 > n:
				k2end += 2
			case y2 > m:
				k2start += 2
			case !front:
				k1off := vOff + delta - k2
				if k1off >= 0 && k1off < vLen && v1[k1off] != -1 {
					x1 := v1[k1off]
					y1 := vOff + x1 - k1off
					if x1 >= n-x2 {
						return a0 + x1, b0 + y1, true
					}
				}
			}
		}
	}
	return 0, 0, false
}

// normalize reorders each run of non-equal ops so deletions precede
// insertions, and recomputes the A/B positions accordingly.
func normalize(ops []Op) []Op {
	out := make([]Op, 0, len(ops))
	a, b := 0, 0
	for i := 0; i < len(ops); {
		if ops[i].Kind == OpEqual {
			out = append(out, Op{Kind: OpEqual, A: a, B: b})
			a++
			b++
			i++
			continue
		}
		dels, ins := 0, 0
		for ; i < len(ops) && ops[i].Kind != OpEqual; i++ {
			if ops[i].Kind == OpDelete {
				dels++
			} else {
				ins++
			}
		}
		for j := 0; j < dels; j++ {
			out = append(out, Op{Kind: OpDelete, A: a, B: b})
			a++
		}
		for j := 0; j < ins; j++ {
			out = append(out, Op{Kind: OpInsert, A: a, B: b})
			b++
		}
	}
	return out
}
