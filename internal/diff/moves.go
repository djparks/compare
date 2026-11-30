package diff

import (
	"slices"
	"sort"
	"unicode"
	"unicode/utf8"
)

// Move is a block of lines deleted in one place and inserted, unchanged
// (by key), somewhere else: code that was moved rather than rewritten.
// Left and Right are 0-based first lines; Len is the number of lines.
type Move struct {
	Left  int `json:"left"`
	Right int `json:"right"`
	Len   int `json:"len"`
}

// A moved block must carry some content: at least minMoveLines lines that
// aren't trivial, or one long line. Trivial lines (blank, "}", "end") alone
// would turn every shifted brace into a "move".
const (
	minMoveLines     = 2
	minMoveLineChars = 16
	trivialChars     = 3
	// maxMoveCandidates bounds the places a line is looked for, so files
	// with many repeated lines stay fast.
	maxMoveCandidates = 64
)

// contentChars counts the non-space runes of s, stopping at limit.
func contentChars(s string, limit int) int {
	n := 0
	for _, r := range s {
		if !unicode.IsSpace(r) {
			n++
			if n >= limit {
				return n
			}
		}
	}
	return n
}

// DetectMoves finds blocks of deleted lines that were inserted elsewhere,
// given the edit script and the inputs it was computed from. Each line
// belongs to at most one move; longer blocks are found first. Minor
// (skipped) lines are never part of a move.
func DetectMoves(ops []Op, left, right Input) []Move {
	nA, nB := len(left.Keys), len(right.Keys)
	del := make([]bool, nA)
	ins := make([]bool, nB)
	anyDel, anyIns := false, false
	for _, op := range ops {
		switch {
		case op.Minor:
		case op.Kind == OpDelete:
			del[op.A], anyDel = true, true
		case op.Kind == OpInsert:
			ins[op.B], anyIns = true, true
		}
	}
	if !anyDel || !anyIns {
		return nil
	}
	// Where each inserted key appears.
	where := map[string][]int{}
	for j := 0; j < nB; j++ {
		if ins[j] && contentChars(right.Keys[j], trivialChars) >= trivialChars {
			if l := where[right.Keys[j]]; len(l) < maxMoveCandidates {
				where[right.Keys[j]] = append(l, j)
			}
		}
	}
	// Every candidate block: the longest run from each start pair.
	type cand struct{ a, b, n, weight int }
	var cands []cand
	for i := 0; i < nA; i++ {
		if !del[i] {
			continue
		}
		// Start only at a block's first line (not inside a longer run).
		for _, j := range where[left.Keys[i]] {
			if i > 0 && j > 0 && del[i-1] && ins[j-1] && left.Keys[i-1] == right.Keys[j-1] {
				continue
			}
			n, solid, weight := 0, 0, 0
			for i+n < nA && j+n < nB && del[i+n] && ins[j+n] && left.Keys[i+n] == right.Keys[j+n] {
				c := contentChars(left.Keys[i+n], 1<<30)
				if c >= trivialChars {
					solid++
				}
				weight += c
				n++
			}
			if solid >= minMoveLines || (solid == 1 && weight >= minMoveLineChars) {
				cands = append(cands, cand{i, j, n, weight})
			}
		}
	}
	if len(cands) == 0 {
		return nil
	}
	sort.SliceStable(cands, func(x, y int) bool {
		if cands[x].n != cands[y].n {
			return cands[x].n > cands[y].n
		}
		return cands[x].weight > cands[y].weight
	})
	usedA := make([]bool, nA)
	usedB := make([]bool, nB)
	var moves []Move
	for _, c := range cands {
		// Take the part of the block whose lines are still free (a longer
		// block may have claimed some).
		ok := true
		for k := 0; k < c.n; k++ {
			if usedA[c.a+k] || usedB[c.b+k] {
				ok = false
				break
			}
		}
		if !ok {
			continue
		}
		for k := 0; k < c.n; k++ {
			usedA[c.a+k], usedB[c.b+k] = true, true
		}
		moves = append(moves, Move{Left: c.a, Right: c.b, Len: c.n})
	}
	sort.Slice(moves, func(x, y int) bool { return moves[x].Left < moves[y].Left })
	return moves
}

// moveMasks marks the lines that are part of a move on each side.
func moveMasks(moves []Move, nA, nB int) (a, b []bool) {
	if len(moves) == 0 {
		return nil, nil
	}
	a, b = make([]bool, nA), make([]bool, nB)
	for _, m := range moves {
		for k := 0; k < m.Len; k++ {
			a[m.Left+k], b[m.Right+k] = true, true
		}
	}
	return a, b
}

// --- similarity pairing ----------------------------------------------------

// pairThreshold is the similarity two lines need to be paired on their
// merits; leftover lines are paired in order between those pairs.
const pairThreshold = 0.45

// maxPairCells caps the deleted × inserted lines scored in one run;
// bigger runs are paired in order.
const maxPairCells = 250 * 250

// maxSimBytes is how much of each line takes part in scoring.
const maxSimBytes = 400

// bigrams returns the character bigrams of a line (leading and trailing
// space removed, letters lowercased) for Dice similarity, packed into
// uint64s and sorted, so two lines intersect in one linear merge.
func bigrams(s string) []uint64 {
	start, end := 0, len(s)
	for start < end {
		r, n := utf8.DecodeRuneInString(s[start:])
		if !unicode.IsSpace(r) {
			break
		}
		start += n
	}
	for end > start {
		r, n := utf8.DecodeLastRuneInString(s[start:end])
		if !unicode.IsSpace(r) {
			break
		}
		end -= n
	}
	s = s[start:end]
	if len(s) > maxSimBytes {
		s = s[:maxSimBytes]
	}
	out := make([]uint64, 0, len(s))
	var prev rune = -1
	for _, r := range s {
		r = unicode.ToLower(r)
		if prev >= 0 {
			out = append(out, uint64(uint32(prev))<<32|uint64(uint32(r)))
		}
		prev = r
	}
	if prev >= 0 && len(out) == 0 {
		out = append(out, uint64(uint32(prev))<<32|0xffffffff) // a one-character line
	}
	slices.Sort(out)
	return out
}

// Similarity scores two lines from 0 (nothing in common) to 1 (the same,
// ignoring case and leading and trailing space), by shared character pairs.
func Similarity(a, b string) float64 {
	return dice(bigrams(a), bigrams(b))
}

// dice is 2·|x∩y| / (|x|+|y|) over two sorted multisets.
func dice(x, y []uint64) float64 {
	if len(x)+len(y) == 0 {
		return 1
	}
	common := 0
	for i, j := 0, 0; i < len(x) && j < len(y); {
		switch {
		case x[i] == y[j]:
			common++
			i++
			j++
		case x[i] < y[j]:
			i++
		default:
			j++
		}
	}
	return 2 * float64(common) / float64(len(x)+len(y))
}

// pairSimilar pairs the deleted and inserted lines of a change run that
// resemble each other, keeping order on both sides (the best total
// similarity, by dynamic programming). Lines left over between two pairs
// are then paired in order, so a rewritten line still sits opposite its
// replacement. Lines marked noPair are never paired.
func pairSimilar(dels, ins []runLine, left, right []string) [][2]int {
	var di, ij []int // indexes of pairable lines
	for i, d := range dels {
		if !d.noPair {
			di = append(di, i)
		}
	}
	for j, d := range ins {
		if !d.noPair {
			ij = append(ij, j)
		}
	}
	n, m := len(di), len(ij)
	if n == 0 || m == 0 {
		return nil
	}
	if n*m > maxPairCells || (n == 1 && m == 1) {
		return pairInOrder(dels, ins)
	}
	bl := make([][]uint64, n)
	for x, i := range di {
		bl[x] = bigrams(left[dels[i].line])
	}
	br := make([][]uint64, m)
	for y, j := range ij {
		br[y] = bigrams(right[ins[j].line])
	}
	// best[x][y]: best score using the first x and y lines.
	best := make([][]float64, n+1)
	for x := range best {
		best[x] = make([]float64, m+1)
	}
	sim := make([][]float64, n)
	for x := 0; x < n; x++ {
		sim[x] = make([]float64, m)
		for y := 0; y < m; y++ {
			sim[x][y] = dice(bl[x], br[y])
			v := max(best[x][y+1], best[x+1][y])
			if s := sim[x][y]; s >= pairThreshold && best[x][y]+s > v {
				v = best[x][y] + s
			}
			best[x+1][y+1] = v
		}
	}
	// Trace back the chosen pairs (prefer pairing on ties, to keep lines
	// that are equally good in order).
	var good [][2]int
	for x, y := n, m; x > 0 && y > 0; {
		s := sim[x-1][y-1]
		switch {
		case s >= pairThreshold && best[x][y] == best[x-1][y-1]+s:
			good = append(good, [2]int{x - 1, y - 1})
			x, y = x-1, y-1
		case best[x][y] == best[x-1][y]:
			x--
		default:
			y--
		}
	}
	for l, r := 0, len(good)-1; l < r; l, r = l+1, r-1 {
		good[l], good[r] = good[r], good[l]
	}
	// Fill the gaps between good pairs in order.
	var pairs [][2]int
	px, py := 0, 0
	fill := func(toX, toY int) {
		for px < toX && py < toY {
			pairs = append(pairs, [2]int{di[px], ij[py]})
			px, py = px+1, py+1
		}
		px, py = toX, toY
	}
	for _, g := range good {
		fill(g[0], g[1])
		pairs = append(pairs, [2]int{di[g[0]], ij[g[1]]})
		px, py = g[0]+1, g[1]+1
	}
	fill(n, m)
	return pairs
}
