// Package diff computes line-level differences between two texts and turns
// them into aligned rows suitable for a side-by-side view.
//
// Phase 0 scope: a straightforward Myers diff over comparison keys, plus an
// aligned-row generator that pairs changed lines in order. Phase 1 adds
// options, alternative algorithms, intra-line diffs and constraints (anchors
// and isolations).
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
}

// Lines returns the edit script that turns a into b. Lines are compared with
// ==, so callers control what "equal" means by choosing the keys (for
// example, case-folded or whitespace-trimmed text).
//
// Within each run of changes, all deletions come before all insertions,
// matching the convention of diff -u.
func Lines(a, b []string) []Op {
	ia, ib := intern(a, b)

	// Trim the common prefix and suffix: cheap, and it keeps the Myers
	// search space (and memory) proportional to the changed region.
	pre := 0
	for pre < len(ia) && pre < len(ib) && ia[pre] == ib[pre] {
		pre++
	}
	suf := 0
	for suf < len(ia)-pre && suf < len(ib)-pre && ia[len(ia)-1-suf] == ib[len(ib)-1-suf] {
		suf++
	}

	ops := make([]Op, 0, len(a)+len(b))
	for i := 0; i < pre; i++ {
		ops = append(ops, Op{OpEqual, i, i})
	}
	for _, op := range myers(ia[pre:len(ia)-suf], ib[pre:len(ib)-suf]) {
		op.A += pre
		op.B += pre
		ops = append(ops, op)
	}
	for i := 0; i < suf; i++ {
		ops = append(ops, Op{OpEqual, len(a) - suf + i, len(b) - suf + i})
	}
	return normalize(ops)
}

// intern maps each distinct line to a small integer so the inner loop
// compares ints instead of strings.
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

// myers implements the greedy O((N+M)D) algorithm from Eugene Myers, "An
// O(ND) Difference Algorithm and Its Variations" (1986). It keeps one
// snapshot of the frontier per edit distance d (O(D²) memory). A
// linear-space variant can replace it in Phase 1 if benchmarks call for it.
func myers(a, b []int) []Op {
	n, m := len(a), len(b)
	if n == 0 && m == 0 {
		return nil
	}
	maxD := n + m
	off := maxD + 1
	v := make([]int, 2*maxD+3)
	var trace [][]int // trace[d] = v[off-d-1 : off+d+2] before round d

	for d := 0; d <= maxD; d++ {
		snap := make([]int, 2*d+3)
		copy(snap, v[off-d-1:off+d+2])
		trace = append(trace, snap)

		for k := -d; k <= d; k += 2 {
			var x int
			if k == -d || (k != d && v[off+k-1] < v[off+k+1]) {
				x = v[off+k+1] // move down: insertion
			} else {
				x = v[off+k-1] + 1 // move right: deletion
			}
			y := x - k
			for x < n && y < m && a[x] == b[y] {
				x++
				y++
			}
			v[off+k] = x
			if x >= n && y >= m {
				return backtrack(trace, n, m)
			}
		}
	}
	panic("diff: myers did not terminate") // unreachable
}

func backtrack(trace [][]int, n, m int) []Op {
	ops := make([]Op, 0, n+m)
	x, y := n, m
	for d := len(trace) - 1; d >= 0; d-- {
		snap := trace[d]
		at := func(k int) int { return snap[k+d+1] }
		k := x - y
		var prevK int
		if k == -d || (k != d && at(k-1) < at(k+1)) {
			prevK = k + 1
		} else {
			prevK = k - 1
		}
		prevX := at(prevK)
		prevY := prevX - prevK
		for x > prevX && y > prevY {
			x--
			y--
			ops = append(ops, Op{OpEqual, x, y})
		}
		if d > 0 {
			if x == prevX {
				y--
				ops = append(ops, Op{OpInsert, x, y})
			} else {
				x--
				ops = append(ops, Op{OpDelete, x, y})
			}
		}
		x, y = prevX, prevY
	}
	for i, j := 0, len(ops)-1; i < j; i, j = i+1, j-1 {
		ops[i], ops[j] = ops[j], ops[i]
	}
	return ops
}

// normalize reorders each run of non-equal ops so deletions precede
// insertions, and recomputes the A/B positions accordingly.
func normalize(ops []Op) []Op {
	out := make([]Op, 0, len(ops))
	a, b := 0, 0
	for i := 0; i < len(ops); {
		if ops[i].Kind == OpEqual {
			out = append(out, Op{OpEqual, a, b})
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
			out = append(out, Op{OpDelete, a, b})
			a++
		}
		for j := 0; j < ins; j++ {
			out = append(out, Op{OpInsert, a, b})
			b++
		}
	}
	return out
}
