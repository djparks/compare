package diff

import "fmt"

// Algorithm selects the line-matching algorithm.
type Algorithm uint8

const (
	// Myers finds a minimal diff (fewest inserted and deleted lines). It's
	// what diff(1) does, but when several minimal diffs exist it may match
	// common lines (blank lines, braces) in surprising places.
	Myers Algorithm = iota
	// Histogram (git diff --histogram) anchors on the rarest lines that both
	// sides share, which usually reads better for code: unique lines such as
	// function signatures line up and blank lines don't drive the match. The
	// result is not always minimal. Regions without a usable anchor fall
	// back to Myers.
	Histogram
)

var algorithmNames = [...]string{"myers", "histogram"}

func (a Algorithm) String() string {
	if int(a) < len(algorithmNames) {
		return algorithmNames[a]
	}
	return fmt.Sprintf("Algorithm(%d)", a)
}

// ParseAlgorithm returns the algorithm with the given name ("myers" or
// "histogram").
func ParseAlgorithm(name string) (Algorithm, error) {
	for i, n := range algorithmNames {
		if n == name {
			return Algorithm(i), nil
		}
	}
	return 0, fmt.Errorf("diff: unknown algorithm %q (want myers or histogram)", name)
}

const (
	// maxChain: lines occurring more often than this in a region are too
	// common to anchor on (JGit uses the same limit).
	maxChain = 64
	// maxHistogramDepth bounds the recursion; deeper regions use Myers.
	maxHistogramDepth = 1024
)

// histogram appends the ops for a[a0:a1] versus b[b0:b1] using the
// histogram algorithm (after JGit's HistogramDiff).
func (d *differ) histogram(a0, a1, b0, b1, depth int) {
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
		as, ae, bs, be, ok := d.histogramAnchor(a0, a1, b0, b1)
		if !ok || depth >= maxHistogramDepth {
			d.compare(a0, a1, b0, b1) // no rare common line: use Myers here
			break
		}
		d.histogram(a0, as, b0, bs, depth+1)
		for i := 0; i < ae-as; i++ {
			d.ops = append(d.ops, Op{Kind: OpEqual, A: as + i, B: bs + i})
		}
		d.histogram(ae, a1, be, b1, depth+1)
	}

	for i := 0; i < suffix; i++ {
		d.ops = append(d.ops, Op{Kind: OpEqual, A: a1 + i, B: b1 + i})
	}
}

// histogramAnchor finds the matching region a[as:ae] == b[bs:be] to split
// on: among regions that contain a line occurring at most maxChain times in
// a, the one whose rarest line is rarest, preferring longer regions.
//
// Occurrence counts and position chains live in flat arrays indexed by line
// id (see histogramTables), filled for this region and cleared before
// returning, so no allocation happens per call.
func (d *differ) histogramAnchor(a0, a1, b0, b1 int) (as, ae, bs, be int, ok bool) {
	h := d.histogramTables()
	// Chain each id's positions in a, in increasing order: head[id] is the
	// first position, next[i] the one after i (-1 ends the chain).
	for i := a1 - 1; i >= a0; i-- {
		id := d.a[i] - h.minID
		h.count[id]++
		h.next[i] = h.head[id]
		h.head[id] = int32(i)
	}
	defer func() {
		for i := a0; i < a1; i++ {
			id := d.a[i] - h.minID
			h.count[id], h.head[id] = 0, -1
		}
	}()
	count := func(id int) int {
		if id -= h.minID; id < 0 || id >= len(h.count) {
			return 0 // only in b
		}
		return int(h.count[id])
	}

	best := maxChain + 1 // lowest occurrence count seen in a chosen region
	for bi := b0; bi < b1; {
		c := count(d.b[bi])
		if c == 0 || c > maxChain || c > best {
			bi++
			continue
		}
		next := bi + 1
		for ai := int(h.head[d.b[bi]-h.minID]); ai >= 0; ai = int(h.next[ai]) {
			// Grow the match in both directions, tracking its rarest line.
			s, t, e, f := ai, bi, ai+1, bi+1
			rc := c
			for s > a0 && t > b0 && d.a[s-1] == d.b[t-1] {
				s, t = s-1, t-1
				rc = min(rc, count(d.a[s]))
			}
			for e < a1 && f < b1 && d.a[e] == d.b[f] {
				rc = min(rc, count(d.a[e]))
				e, f = e+1, f+1
			}
			next = max(next, f)
			// Among equally good regions (same length, same rarity), take
			// the one nearest the middle. The result is just as good, but
			// the recursion splits evenly: always taking the first made
			// files with many similar change blocks quadratic (139 ms for
			// 100k lines with 1% changed, versus 11 ms for Myers).
			tie := ok && e-s == ae-as && rc == best && centreDist(s, a0, a1) < centreDist(as, a0, a1)
			if !ok || e-s > ae-as || rc < best || tie {
				as, ae, bs, be, best, ok = s, e, t, f, rc, true
			}
		}
		bi = next // the region just matched can't hold a better start
	}
	return as, ae, bs, be, ok
}

// histTables are the reusable arrays behind histogramAnchor.
type histTables struct {
	minID int
	count []int32 // occurrences of each id in the current region of a
	head  []int32 // first position of each id in the region, or -1
	next  []int32 // next position of the same id, by position in a
}

// histogramTables allocates the tables on first use. Ids span from the
// smallest (negative ids are isolated lines) to the largest in a.
func (d *differ) histogramTables() *histTables {
	if d.hist != nil {
		return d.hist
	}
	lo, hi := 0, -1
	for i, id := range d.a {
		if i == 0 || id < lo {
			lo = id
		}
		if i == 0 || id > hi {
			hi = id
		}
	}
	h := &histTables{
		minID: lo,
		count: make([]int32, hi-lo+1),
		head:  make([]int32, hi-lo+1),
		next:  make([]int32, len(d.a)),
	}
	for i := range h.head {
		h.head[i] = -1
	}
	d.hist = h
	return h
}

// centreDist is how far position i is from the middle of [lo, hi).
func centreDist(i, lo, hi int) int {
	d := 2*i - (lo + hi)
	if d < 0 {
		return -d
	}
	return d
}
