package diff

import (
	"errors"
	"fmt"
	"math/rand"
	"reflect"
	"strings"
	"testing"
)

// rowStrings renders rows compactly: "kind left|right", "-" for filler.
func rowStrings(rows []AlignedRow) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		l, rt := "-", "-"
		if r.Left != nil {
			l = r.Left.Text
		}
		if r.Right != nil {
			rt = r.Right.Text
		}
		out[i] = fmt.Sprintf("%s %s|%s", r.Kind, l, rt)
	}
	return out
}

func alignWith(t *testing.T, a, b []string, c *Constraints) []string {
	t.Helper()
	ops, err := LinesWith(a, b, c)
	if err != nil {
		t.Fatal(err)
	}
	apply(t, ops, a, b)
	rows := AlignWith(ops, a, b, c)
	checkRows(t, rows, a, b)
	return rowStrings(rows)
}

// checkRows verifies the invariants every row list must satisfy: each line
// of each side appears exactly once, in order, and kinds match the sides.
func checkRows(t *testing.T, rows []AlignedRow, a, b []string) {
	t.Helper()
	nextL, nextR := 1, 1
	for i, r := range rows {
		if r.Left != nil {
			if r.Left.Num != nextL {
				t.Fatalf("row %d: left line %d, want %d", i, r.Left.Num, nextL)
			}
			nextL++
		}
		if r.Right != nil {
			if r.Right.Num != nextR {
				t.Fatalf("row %d: right line %d, want %d", i, r.Right.Num, nextR)
			}
			nextR++
		}
		want := map[RowKind]bool{
			RowSame:      r.Left != nil && r.Right != nil && r.Left.Text == r.Right.Text,
			RowChanged:   r.Left != nil && r.Right != nil,
			RowLeftOnly:  r.Left != nil && r.Right == nil,
			RowRightOnly: r.Left == nil && r.Right != nil,
		}[r.Kind]
		if !want {
			t.Fatalf("row %d: kind %s inconsistent with %+v", i, r.Kind, r)
		}
	}
	if nextL != len(a)+1 || nextR != len(b)+1 {
		t.Fatalf("rows cover %d/%d lines, want %d/%d", nextL-1, nextR-1, len(a), len(b))
	}
}

// The example from the Beyond Compare screenshots: Isolate on left "3"
// splits the 3|5 changed row into left-only then right-only.
func TestIsolateBeyondCompareExample(t *testing.T) {
	a := split("Gibberish,1,2,3,4")
	b := split("Gibberish,1,2,5,4")
	want := []string{
		"same Gibberish|Gibberish",
		"same 1|1",
		"same 2|2",
		"left-only 3|-",
		"right-only -|5",
		"same 4|4",
	}
	for _, side := range []Side{Left, Right} {
		t.Run("isolate "+side.String(), func(t *testing.T) {
			c := &Constraints{Isolations: []Isolation{{Side: side, Start: 3, End: 4}}}
			if got := alignWith(t, a, b, c); !reflect.DeepEqual(got, want) {
				t.Errorf("rows:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
			}
		})
	}
}

// Isolating one line of a larger change run must let the rest re-pair
// without breaking line order.
func TestIsolateInsideLargerRun(t *testing.T) {
	a := split("x,d1,d2,d3,y")
	b := split("x,i1,i2,y")
	c := &Constraints{Isolations: []Isolation{{Side: Left, Start: 1, End: 2}}} // d1
	want := []string{
		"same x|x",
		"left-only d1|-",
		"changed d2|i1",
		"changed d3|i2",
		"same y|y",
	}
	if got := alignWith(t, a, b, c); !reflect.DeepEqual(got, want) {
		t.Errorf("rows:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// Isolating a line that is equal on both sides unpairs it too. (Open
// question in Plan.md 4.5: confirm this matches Beyond Compare.)
func TestIsolateEqualLine(t *testing.T) {
	a := split("a,b,c")
	b := split("a,b,c")
	c := &Constraints{Isolations: []Isolation{{Side: Left, Start: 1, End: 2}}}
	want := []string{"same a|a", "left-only b|-", "right-only -|b", "same c|c"}
	if got := alignWith(t, a, b, c); !reflect.DeepEqual(got, want) {
		t.Errorf("rows:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// Align With pairs lines the diff would not: here "foo" with "bar"
// instead of with "zzz".
func TestAnchorChangedPair(t *testing.T) {
	a := split("p,foo,q")
	b := split("p,zzz,bar,q")

	if got, want := rowStrings(Align(Lines(a, b), a, b)), []string{
		"same p|p", "changed foo|zzz", "right-only -|bar", "same q|q",
	}; !reflect.DeepEqual(got, want) {
		t.Fatalf("unconstrained rows:\n%s", strings.Join(got, "\n"))
	}

	c := &Constraints{Anchors: []Anchor{{Left: 1, Right: 2}}}
	want := []string{"same p|p", "right-only -|zzz", "changed foo|bar", "same q|q"}
	if got := alignWith(t, a, b, c); !reflect.DeepEqual(got, want) {
		t.Errorf("rows:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// An anchor on equal lines overrides the diff's choice of which copy
// matches: a moved block is shown as moved around the anchored line.
func TestAnchorEqualPair(t *testing.T) {
	a := split("a,b,c,X")
	b := split("X,a,b,c")
	c := &Constraints{Anchors: []Anchor{{Left: 3, Right: 0}}}
	want := []string{
		"left-only a|-", "left-only b|-", "left-only c|-",
		"same X|X",
		"right-only -|a", "right-only -|b", "right-only -|c",
	}
	if got := alignWith(t, a, b, c); !reflect.DeepEqual(got, want) {
		t.Errorf("rows:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// Pairing must not cross an anchor: a deletion before the anchor can't pair
// with an insertion after it.
func TestAnchorBlocksPairingAcross(t *testing.T) {
	a := split("d,A,e")
	b := split("A2,i,e")
	c := &Constraints{Anchors: []Anchor{{Left: 1, Right: 0}}} // A <-> A2
	want := []string{"left-only d|-", "changed A|A2", "right-only -|i", "same e|e"}
	if got := alignWith(t, a, b, c); !reflect.DeepEqual(got, want) {
		t.Errorf("rows:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestAnchorsInAnyOrder(t *testing.T) {
	a := split("a,b,c,d")
	b := split("w,x,y,z")
	c := &Constraints{Anchors: []Anchor{{Left: 3, Right: 3}, {Left: 0, Right: 0}}}
	got := alignWith(t, a, b, c)
	if got[0] != "changed a|w" || got[len(got)-1] != "changed d|z" {
		t.Errorf("rows: %q", got)
	}
}

func TestValidate(t *testing.T) {
	tests := []struct {
		name string
		c    Constraints
		want error
	}{
		{"ok", Constraints{Anchors: []Anchor{{Left: 0, Right: 1}, {Left: 2, Right: 3}}, Isolations: []Isolation{{Left, 1, 2}}}, nil},
		{"anchor out of range", Constraints{Anchors: []Anchor{{Left: 5, Right: 0}}}, ErrOutOfRange},
		{"negative anchor", Constraints{Anchors: []Anchor{{Left: -1, Right: 0}}}, ErrOutOfRange},
		{"crossing", Constraints{Anchors: []Anchor{{Left: 0, Right: 3}, {Left: 2, Right: 1}}}, ErrAnchorsCross},
		{"shared left line", Constraints{Anchors: []Anchor{{Left: 1, Right: 1}, {Left: 1, Right: 2}}}, ErrAnchorsOverlap},
		{"shared right line", Constraints{Anchors: []Anchor{{Left: 0, Right: 2}, {Left: 1, Right: 2}}}, ErrAnchorsOverlap},
		{"anchor isolated", Constraints{Anchors: []Anchor{{Left: 1, Right: 1}}, Isolations: []Isolation{{Right, 0, 2}}}, ErrAnchorIsolated},
		{"empty isolation", Constraints{Isolations: []Isolation{{Left, 2, 2}}}, ErrEmptyIsolation},
		{"isolation out of range", Constraints{Isolations: []Isolation{{Right, 3, 9}}}, ErrOutOfRange},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.c.Validate(4, 4)
			if !errors.Is(err, tt.want) || (tt.want == nil) != (err == nil) {
				t.Errorf("Validate() = %v, want %v", err, tt.want)
			}
			if _, lerr := LinesWith(make([]string, 4), make([]string, 4), &tt.c); (lerr == nil) != (err == nil) {
				t.Errorf("LinesWith error = %v, Validate error = %v", lerr, err)
			}
		})
	}
}

func TestNilConstraintsMatchUnconstrained(t *testing.T) {
	a, b := split("a,b,c,d"), split("a,x,c,y,d")
	ops, err := LinesWith(a, b, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(ops, Lines(a, b)) {
		t.Error("LinesWith(nil) differs from Lines")
	}
	if !reflect.DeepEqual(AlignWith(ops, a, b, nil), Align(ops, a, b)) {
		t.Error("AlignWith(nil) differs from Align")
	}
}

// Random inputs with random valid constraints must always produce a script
// that reproduces both inputs and rows that satisfy every invariant,
// with each constraint honoured.
func TestConstraintsRandom(t *testing.T) {
	r := rand.New(rand.NewSource(2))
	gen := func() []string {
		s := make([]string, 1+r.Intn(25))
		for i := range s {
			s[i] = string(rune('a' + r.Intn(4)))
		}
		return s
	}
	for iter := 0; iter < 3000; iter++ {
		a, b := gen(), gen()
		c := &Constraints{}
		// Increasing anchors (never crossing).
		la, lb := 0, 0
		for la < len(a) && lb < len(b) && r.Intn(3) > 0 {
			la += r.Intn(4)
			lb += r.Intn(4)
			if la >= len(a) || lb >= len(b) {
				break
			}
			c.Anchors = append(c.Anchors, Anchor{Left: la, Right: lb})
			la, lb = la+1, lb+1
		}
		// Isolations on lines that aren't anchored.
		for k := r.Intn(3); k > 0; k-- {
			side := Side(r.Intn(2))
			n := len(a)
			if side == Right {
				n = len(b)
			}
			line := r.Intn(n)
			if !anchoredOn(c, side, line) {
				c.Isolations = append(c.Isolations, Isolation{side, line, line + 1})
			}
		}

		ops, err := LinesWith(a, b, c)
		if err != nil {
			t.Fatalf("valid constraints rejected: %v\n%+v", err, c)
		}
		apply(t, ops, a, b)
		rows := AlignWith(ops, a, b, c)
		checkRows(t, rows, a, b)
		for _, row := range rows {
			if row.Left != nil && row.Right != nil {
				if c.isolated(Left, row.Left.Num-1) || c.isolated(Right, row.Right.Num-1) {
					t.Fatalf("isolated line paired: %+v\nconstraints %+v", row, c)
				}
			}
		}
		for _, an := range c.Anchors {
			if !rowPairs(rows, an.Left+1, an.Right+1) {
				t.Fatalf("anchor %+v not on one row\na=%q b=%q\n%s", an, a, b, strings.Join(rowStrings(rows), "\n"))
			}
		}
	}
}

// Random inputs, random skip masks and random constraints together.
func TestSkipRandom(t *testing.T) {
	r := rand.New(rand.NewSource(3))
	gen := func() ([]string, []bool) {
		s := make([]string, r.Intn(20))
		skip := make([]bool, len(s))
		for i := range s {
			if r.Intn(4) == 0 {
				s[i], skip[i] = "", true // a "blank" line
			} else {
				s[i] = string(rune('a' + r.Intn(3)))
			}
		}
		return s, skip
	}
	filtered := func(s []string, skip []bool) []string {
		var out []string
		for i, v := range s {
			if !skip[i] {
				out = append(out, v)
			}
		}
		return out
	}
	for iter := 0; iter < 3000; iter++ {
		a, skipA := gen()
		b, skipB := gen()
		var c *Constraints
		if len(a) > 0 && len(b) > 0 && r.Intn(2) == 0 {
			c = &Constraints{Anchors: []Anchor{{Left: r.Intn(len(a)), Right: r.Intn(len(b))}}}
			if r.Intn(2) == 0 {
				side, n := Left, len(a)
				if r.Intn(2) == 0 {
					side, n = Right, len(b)
				}
				if line := r.Intn(n); !anchoredOn(c, side, line) {
					c.Isolations = []Isolation{{side, line, line + 1}}
				}
			}
		}
		alg := Algorithm(iter % 2) // alternate Myers and Histogram
		// A third of the cases also slide runs with the indent heuristic.
		ops, err := Compare(Input{a, skipA}, Input{b, skipB}, Options{Algorithm: alg, Constraints: c, IndentHeuristic: iter%3 == 0})
		if err != nil {
			t.Fatal(err)
		}
		apply(t, ops, a, b)
		for _, op := range ops {
			if op.Minor && ((op.Kind == OpDelete && !skipA[op.A]) || (op.Kind == OpInsert && !skipB[op.B])) {
				t.Fatalf("Minor op on a line that isn't skipped: %+v", op)
			}
		}
		rows := AlignWith(ops, a, b, c)
		checkRows(t, rows, a, b)
		if c.IsZero() {
			want := reflect.DeepEqual(filtered(a, skipA), filtered(b, skipB))
			if got := Identical(ops); got != want {
				t.Fatalf("Identical = %v, want %v\na=%q %v\nb=%q %v", got, want, a, skipA, b, skipB)
			}
		}
	}
}

func anchoredOn(c *Constraints, side Side, line int) bool {
	for _, an := range c.Anchors {
		if (side == Left && an.Left == line) || (side == Right && an.Right == line) {
			return true
		}
	}
	return false
}

func rowPairs(rows []AlignedRow, l, r int) bool {
	for _, row := range rows {
		if row.Left != nil && row.Right != nil && row.Left.Num == l && row.Right.Num == r {
			return true
		}
	}
	return false
}

// blockRegionOK checks a block anchor's promise in the rows: the rows from
// the first to the last line of either block hold only lines of the two
// blocks (or filler), so nothing outside a block shares a row with anything
// inside, and the blocks start together.
func blockRegionOK(rows []AlignedRow, an Anchor) error {
	le, re := an.Ends()
	inL := func(n int) bool { return n-1 >= an.Left && n-1 < le }
	inR := func(n int) bool { return n-1 >= an.Right && n-1 < re }
	first, last := -1, -1
	for i, row := range rows {
		if (row.Left != nil && inL(row.Left.Num)) || (row.Right != nil && inR(row.Right.Num)) {
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	if first < 0 {
		return fmt.Errorf("block %+v not in rows", an)
	}
	for i := first; i <= last; i++ {
		row := rows[i]
		if row.Left != nil && !inL(row.Left.Num) {
			return fmt.Errorf("row %d: left line %d outside block %+v", i, row.Left.Num, an)
		}
		if row.Right != nil && !inR(row.Right.Num) {
			return fmt.Errorf("row %d: right line %d outside block %+v", i, row.Right.Num, an)
		}
	}
	return nil
}

// Aligning a block with a block: here the left's "b c" is aligned with the
// right's "c x b". Unconstrained, "a" and "d" frame the change; the block
// keeps everything inside it, and its lines are matched by the diff.
func TestAnchorBlock(t *testing.T) {
	a := split("a,b,c,d")
	b := split("a,c,x,b,d")
	an := Anchor{Left: 1, LeftEnd: 3, Right: 1, RightEnd: 4}
	c := &Constraints{Anchors: []Anchor{an}}
	rows := alignWith(t, a, b, c)
	ops, _ := LinesWith(a, b, c)
	if err := blockRegionOK(AlignWith(ops, a, b, c), an); err != nil {
		t.Fatalf("%v\n%s", err, strings.Join(rows, "\n"))
	}
	if rows[0] != "same a|a" || rows[len(rows)-1] != "same d|d" {
		t.Errorf("block leaked outside its edges:\n%s", strings.Join(rows, "\n"))
	}

	// A block next to a run that would otherwise pair across its edge:
	// left "p" (outside) must not share a row with right "q" (inside).
	a = split("p,k")
	b = split("q,k")
	an = Anchor{Left: 1, LeftEnd: 2, Right: 0, RightEnd: 2}
	c = &Constraints{Anchors: []Anchor{an}}
	got := alignWith(t, a, b, c)
	want := []string{"left-only p|-", "right-only -|q", "same k|k"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("rows = %q, want %q", got, want)
	}
}

func TestValidateBlocks(t *testing.T) {
	tests := []struct {
		name string
		c    Constraints
		want error
	}{
		{"block ok", Constraints{Anchors: []Anchor{{Left: 0, LeftEnd: 2, Right: 1, RightEnd: 4}}}, nil},
		{"block then anchor", Constraints{Anchors: []Anchor{{Left: 0, LeftEnd: 2, Right: 0, RightEnd: 2}, {Left: 2, Right: 2}}}, nil},
		{"empty block", Constraints{Anchors: []Anchor{{Left: 2, LeftEnd: 2, Right: 0, RightEnd: 1}}}, ErrEmptyAnchor},
		{"block past end", Constraints{Anchors: []Anchor{{Left: 2, LeftEnd: 9, Right: 0}}}, ErrOutOfRange},
		{"anchor inside block", Constraints{Anchors: []Anchor{{Left: 0, LeftEnd: 3, Right: 0, RightEnd: 1}, {Left: 2, Right: 3}}}, ErrAnchorsOverlap},
		{"blocks overlap on the right", Constraints{Anchors: []Anchor{{Left: 0, Right: 0, RightEnd: 3}, {Left: 1, Right: 2}}}, ErrAnchorsOverlap},
		{"blocks cross", Constraints{Anchors: []Anchor{{Left: 0, LeftEnd: 2, Right: 2, RightEnd: 4}, {Left: 2, Right: 0}}}, ErrAnchorsCross},
		{"isolated line in block", Constraints{Anchors: []Anchor{{Left: 0, LeftEnd: 3, Right: 0}}, Isolations: []Isolation{{Left, 2, 3}}}, ErrAnchorIsolated},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.c.Validate(4, 4)
			if !errors.Is(err, tt.want) || (tt.want == nil) != (err == nil) {
				t.Errorf("Validate() = %v, want %v", err, tt.want)
			}
		})
	}
}

// Random block and single anchors with isolations: every invariant holds,
// single anchors share a row, and blocks keep to their region.
func TestBlocksRandom(t *testing.T) {
	r := rand.New(rand.NewSource(5))
	gen := func() []string {
		s := make([]string, 1+r.Intn(30))
		for i := range s {
			s[i] = string(rune('a' + r.Intn(4)))
		}
		return s
	}
	for iter := 0; iter < 3000; iter++ {
		a, b := gen(), gen()
		c := &Constraints{}
		la, lb := 0, 0
		for r.Intn(3) > 0 {
			la += r.Intn(4)
			lb += r.Intn(4)
			an := Anchor{Left: la, Right: lb}
			if r.Intn(2) == 0 { // a block
				an.LeftEnd, an.RightEnd = la+1+r.Intn(4), lb+1+r.Intn(4)
			}
			le, re := an.Ends()
			if le > len(a) || re > len(b) {
				break
			}
			c.Anchors = append(c.Anchors, an)
			la, lb = le, re
		}
		for k := r.Intn(3); k > 0; k-- {
			side := Side(r.Intn(2))
			n := len(a)
			if side == Right {
				n = len(b)
			}
			line := r.Intn(n)
			iso := Isolation{side, line, line + 1}
			c.Isolations = append(c.Isolations, iso)
			if c.Validate(len(a), len(b)) != nil {
				c.Isolations = c.Isolations[:len(c.Isolations)-1]
			}
		}
		alg := Algorithm(iter % 2)
		ops, err := Compare(Input{Keys: a}, Input{Keys: b}, Options{Algorithm: alg, Constraints: c, IndentHeuristic: iter%3 == 0})
		if err != nil {
			t.Fatalf("valid constraints rejected: %v\n%+v", err, c)
		}
		apply(t, ops, a, b)
		rows := AlignWith(ops, a, b, c)
		checkRows(t, rows, a, b)
		for _, an := range c.Anchors {
			if an.Single() {
				if !rowPairs(rows, an.Left+1, an.Right+1) {
					t.Fatalf("anchor %+v not on one row", an)
				}
			} else if err := blockRegionOK(rows, an); err != nil {
				t.Fatalf("%v\na=%q b=%q\n%s", err, a, b, strings.Join(rowStrings(rows), "\n"))
			}
		}
		for _, row := range rows {
			if row.Left != nil && row.Right != nil && (c.isolated(Left, row.Left.Num-1) || c.isolated(Right, row.Right.Num-1)) {
				t.Fatalf("isolated line paired: %+v", row)
			}
		}
	}
}
