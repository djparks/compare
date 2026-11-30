package diff

import (
	"math/rand"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func keys(s string) []string { return strings.Split(s, "\n") }

func TestDetectMovesFunction(t *testing.T) {
	a := keys(`package x
func one() {
	alpha := 1
	return alpha
}
func two() {
	beta := 2
	return beta
}
// end`)
	b := keys(`package x
func two() {
	beta := 2
	return beta
}
func one() {
	alpha := 1
	return alpha
}
// end`)
	ops := Lines(a, b)
	moves := DetectMoves(ops, Input{Keys: a}, Input{Keys: b})
	if len(moves) != 1 {
		t.Fatalf("moves %+v", moves)
	}
	m := moves[0]
	// Whichever function the diff kept in place, the other moved (its
	// closing brace may have been matched in place, as a trivial line).
	if m.Len < 3 || a[m.Left] != b[m.Right] || !strings.HasPrefix(a[m.Left], "func") {
		t.Errorf("move %+v", m)
	}
	rows := AlignFull(ops, a, b, AlignOptions{Moves: moves})
	n := 0
	for _, r := range rows {
		if r.Moved {
			n++
			if r.Kind != RowLeftOnly && r.Kind != RowRightOnly {
				t.Errorf("moved row paired: %+v", r)
			}
		}
	}
	if n != 2*m.Len {
		t.Errorf("%d moved rows, want %d", n, 2*m.Len)
	}
}

func TestDetectMovesIgnoresTrivialLines(t *testing.T) {
	// Braces and blank lines shuffle around in every edit; they aren't moves.
	a := keys("a1\n}\n\nb1 is new\n}")
	b := keys("}\n\nc1\n}")
	ops := Lines(a, b)
	if m := DetectMoves(ops, Input{Keys: a}, Input{Keys: b}); len(m) != 0 {
		t.Errorf("moves %+v", m)
	}
	// One long line can move on its own.
	a = keys("x\nthis line is long enough to count\ny\nz")
	b = keys("x\ny\nz\nthis line is long enough to count")
	if m := DetectMoves(Lines(a, b), Input{Keys: a}, Input{Keys: b}); len(m) != 1 || m[0].Len != 1 {
		t.Errorf("long line: %+v", m)
	}
	// A short single line doesn't.
	a = keys("x\nshort\ny\nz")
	b = keys("x\ny\nz\nshort")
	if m := DetectMoves(Lines(a, b), Input{Keys: a}, Input{Keys: b}); len(m) != 0 {
		t.Errorf("short line: %+v", m)
	}
}

func TestDetectMovesSkipsMinor(t *testing.T) {
	a := Input{Keys: keys("first line here\nsecond line here\nx\n\n"), Skip: []bool{false, false, false, true, true}}
	b := Input{Keys: keys("x\nfirst line here\nsecond line here"), Skip: []bool{false, false, false}}
	ops, err := Compare(a, b, Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range DetectMoves(ops, a, b) {
		for k := 0; k < m.Len; k++ {
			if a.Skip[m.Left+k] {
				t.Errorf("minor line in move %+v", m)
			}
		}
	}
}

// Moves never claim a line twice, and every moved line really was deleted
// (left) or inserted (right) with an equal key opposite.
func TestDetectMovesRandom(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	words := []string{"alpha beta", "gamma delta", "}", "", "epsilon zeta", "eta theta", "iota kappa"}
	gen := func() []string {
		out := make([]string, rng.Intn(30))
		for i := range out {
			out[i] = words[rng.Intn(len(words))]
		}
		return out
	}
	for range 2000 {
		a, b := gen(), gen()
		ops := Lines(a, b)
		del, ins := map[int]bool{}, map[int]bool{}
		for _, op := range ops {
			if op.Kind == OpDelete {
				del[op.A] = true
			} else if op.Kind == OpInsert {
				ins[op.B] = true
			}
		}
		usedA, usedB := map[int]bool{}, map[int]bool{}
		for _, m := range DetectMoves(ops, Input{Keys: a}, Input{Keys: b}) {
			for k := 0; k < m.Len; k++ {
				i, j := m.Left+k, m.Right+k
				if !del[i] || !ins[j] || a[i] != b[j] || usedA[i] || usedB[j] {
					t.Fatalf("bad move %+v for %q / %q", m, a, b)
				}
				usedA[i], usedB[j] = true, true
			}
		}
		// Rows still cover every line once, in order.
		rows := AlignFull(ops, a, b, AlignOptions{Moves: DetectMoves(ops, Input{Keys: a}, Input{Keys: b})})
		checkOrder(t, rows, a, b)
	}
}

func checkOrder(t *testing.T, rows []AlignedRow, a, b []string) {
	t.Helper()
	li, ri := 0, 0
	for _, r := range rows {
		if r.Left != nil {
			if r.Left.Num != li+1 {
				t.Fatalf("left out of order at %d", li)
			}
			li++
		}
		if r.Right != nil {
			if r.Right.Num != ri+1 {
				t.Fatalf("right out of order at %d", ri)
			}
			ri++
		}
	}
	if li != len(a) || ri != len(b) {
		t.Fatalf("rows cover %d/%d of %d/%d lines", li, ri, len(a), len(b))
	}
}

func pairsOf(rows []AlignedRow) []string {
	var out []string
	for _, r := range rows {
		if r.Kind == RowChanged {
			out = append(out, r.Left.Text+" | "+r.Right.Text)
		}
	}
	return out
}

func TestSimilarityPairing(t *testing.T) {
	// The Phase 0 spike case: in order, "97 … lazy" sat opposite
	// "100 … sleepy"; the matching number is the better partner.
	a := []string{"start", "The quick brown fox 97 jumps over the lazy dog", "The quick brown fox 100 jumps over the lazy dog", "end"}
	b := []string{"start", "The quick brown fox 100 jumps over the sleepy dog", "end"}
	rows := Align(Lines(a, b), a, b)
	if got := pairsOf(rows); !reflect.DeepEqual(got, []string{a[2] + " | " + b[1]}) {
		t.Errorf("pairs %q", got)
	}
	checkOrder(t, rows, a, b)
	if got := pairsOf(AlignFull(Lines(a, b), a, b, AlignOptions{InOrder: true})); got[0] != a[1]+" | "+b[1] {
		t.Errorf("in order %q", got)
	}

	// An inserted line before an edited one: the edit pairs with its
	// original, the new line stays one-sided.
	a = []string{"x", "total := price * qty", "y"}
	b = []string{"x", "log.Println(\"computing\")", "total := price * quantity", "y"}
	if got := pairsOf(Align(Lines(a, b), a, b)); !reflect.DeepEqual(got, []string{a[1] + " | " + b[2]}) {
		t.Errorf("insert before edit: %q", got)
	}

	// Unrelated rewrites still pair in order (gap filling), as before.
	a = []string{"x", "one", "two", "y"}
	b = []string{"x", "uno", "dos", "y"}
	if got := pairsOf(Align(Lines(a, b), a, b)); !reflect.DeepEqual(got, []string{"one | uno", "two | dos"}) {
		t.Errorf("rewrite: %q", got)
	}
}

func TestSimilarity(t *testing.T) {
	if s := Similarity("  Hello world", "hello world  "); s != 1 {
		t.Errorf("same text: %v", s)
	}
	if s := Similarity("abc", "xyz"); s != 0 {
		t.Errorf("unrelated: %v", s)
	}
	if s := Similarity("", ""); s != 1 {
		t.Errorf("empty: %v", s)
	}
	if s := Similarity("total := price * qty", "total := price * quantity"); s < 0.7 {
		t.Errorf("edit: %v", s)
	}
}

func TestPairingRandomStaysOrdered(t *testing.T) {
	rng := rand.New(rand.NewSource(3))
	for range 2000 {
		gen := func() []string {
			out := make([]string, rng.Intn(20))
			for i := range out {
				out[i] = strings.Repeat(string(rune('a'+rng.Intn(5))), 1+rng.Intn(6))
			}
			return out
		}
		a, b := gen(), gen()
		checkOrder(t, Align(Lines(a, b), a, b), a, b)
	}
}

// BenchmarkDetectMoves: 200k lines with 2,000 changed blocks, a tenth of
// them moved, and many repeated lines (braces, blank lines).
func BenchmarkDetectMoves(b *testing.B) {
	rng := rand.New(rand.NewSource(1))
	a := make([]string, 200000)
	for i := range a {
		switch i % 10 {
		case 0:
			a[i] = "}"
		case 5:
			a[i] = ""
		default:
			a[i] = "line " + strconv.Itoa(i) + " of the file"
		}
	}
	bb := append([]string(nil), a...)
	for k := 0; k < 2000; k++ {
		i := rng.Intn(len(bb) - 10)
		if k%10 == 0 {
			// Move 5 lines to the end.
			blk := append([]string(nil), bb[i:i+5]...)
			bb = append(bb[:i], bb[i+5:]...)
			bb = append(bb, blk...)
		} else {
			bb[i] = "changed " + strconv.Itoa(k)
		}
	}
	ops := Lines(a, bb)
	b.ResetTimer()
	for range b.N {
		DetectMoves(ops, Input{Keys: a}, Input{Keys: bb})
	}
}
