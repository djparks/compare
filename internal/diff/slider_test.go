package diff

import (
	"math/rand"
	"reflect"
	"strings"
	"testing"
)

// opsInsertAt builds the script for b = a with b[p:p+n] inserted, putting
// the inserted run at p even when it could slide.
func opsInsertAt(nA, p, n int) []Op {
	var ops []Op
	for i := 0; i < p; i++ {
		ops = append(ops, Op{Kind: OpEqual, A: i, B: i})
	}
	for j := p; j < p+n; j++ {
		ops = append(ops, Op{Kind: OpInsert, A: p, B: j})
	}
	for i := p; i < nA; i++ {
		ops = append(ops, Op{Kind: OpEqual, A: i, B: i + n})
	}
	return ops
}

// inserted returns the right-side lines the script marks as inserted.
func inserted(ops []Op, b []string) []string {
	var out []string
	for _, op := range ops {
		if op.Kind == OpInsert {
			out = append(out, b[op.B])
		}
	}
	return out
}

var (
	twoFuncs = strings.Split("func a() {\n\tx\n}\n\nfunc c() {\n\tz\n}", "\n")
	// func b inserted between a and c.
	threeFuncs = strings.Split("func a() {\n\tx\n}\n\nfunc b() {\n\ty\n}\n\nfunc c() {\n\tz\n}", "\n")
	wantFuncB  = []string{"func b() {", "\ty", "}", ""}
)

func TestIndentHeuristicInsertedFunction(t *testing.T) {
	// The four inserted lines can be placed at offsets 2, 3 or 4 of the
	// right side ("}\n\nfunc b() {\n\ty", "\nfunc b…}", "func b…\n"); every
	// starting point must end at the whole function plus its blank line.
	for p := 2; p <= 4; p++ {
		ops := opsInsertAt(len(twoFuncs), p, 4)
		// The script must be valid before sliding (the run really can sit here).
		if got := inserted(ops, threeFuncs); len(got) != 4 {
			t.Fatalf("setup at %d: %q", p, got)
		}
		got := inserted(slideIndent(ops, twoFuncs, threeFuncs, nil, nil, nil, nil), threeFuncs)
		if !reflect.DeepEqual(got, wantFuncB) {
			t.Errorf("from offset %d: inserted %q, want %q", p, got, wantFuncB)
		}
		checkScript(t, slideIndent(opsInsertAt(len(twoFuncs), p, 4), twoFuncs, threeFuncs, nil, nil, nil, nil), twoFuncs, threeFuncs)
	}
	// Deleting it slides the same way.
	ops, _ := Compare(Input{Keys: threeFuncs}, Input{Keys: twoFuncs}, Options{IndentHeuristic: true})
	var del []string
	for _, op := range ops {
		if op.Kind == OpDelete {
			del = append(del, threeFuncs[op.A])
		}
	}
	if !reflect.DeepEqual(del, wantFuncB) {
		t.Errorf("deleted %q", del)
	}
}

func TestIndentHeuristicRespectsFixedLines(t *testing.T) {
	ops := opsInsertAt(len(twoFuncs), 2, 4)
	// The "}" on the left (line 2) is anchored: the run can't swap with it.
	fixedA := make([]bool, len(twoFuncs))
	fixedA[2] = true
	got := inserted(slideIndent(ops, twoFuncs, threeFuncs, fixedA, nil, nil, nil), threeFuncs)
	if got[0] != "}" {
		t.Errorf("slid over a fixed line: %q", got)
	}
}

// checkScript verifies a script turns a into b: equal lines match, and every
// line of each side appears once, in order.
func checkScript(t *testing.T, ops []Op, a, b []string) {
	t.Helper()
	i, j := 0, 0
	for _, op := range ops {
		switch op.Kind {
		case OpEqual:
			if op.A != i || op.B != j || a[i] != b[j] {
				t.Fatalf("bad equal %+v at %d/%d", op, i, j)
			}
			i, j = i+1, j+1
		case OpDelete:
			if op.A != i || op.B != j {
				t.Fatalf("bad delete %+v at %d/%d", op, i, j)
			}
			i++
		case OpInsert:
			if op.A != i || op.B != j {
				t.Fatalf("bad insert %+v at %d/%d", op, i, j)
			}
			j++
		}
	}
	if i != len(a) || j != len(b) {
		t.Fatalf("script covers %d/%d of %d/%d", i, j, len(a), len(b))
	}
}

// Sliding keeps every script valid and exactly as long.
func TestIndentHeuristicRandom(t *testing.T) {
	rng := rand.New(rand.NewSource(11))
	lines := []string{"}", "", "\tx", "\t\ty", "func f() {", "z"}
	gen := func() []string {
		out := make([]string, rng.Intn(25))
		for i := range out {
			out[i] = lines[rng.Intn(len(lines))]
		}
		return out
	}
	count := func(ops []Op) int {
		n := 0
		for _, op := range ops {
			if op.Kind != OpEqual {
				n++
			}
		}
		return n
	}
	for range 3000 {
		a, b := gen(), gen()
		for _, alg := range []Algorithm{Myers, Histogram} {
			plain, _ := Compare(Input{Keys: a}, Input{Keys: b}, Options{Algorithm: alg})
			slid, _ := Compare(Input{Keys: a}, Input{Keys: b}, Options{Algorithm: alg, IndentHeuristic: true})
			checkScript(t, slid, a, b)
			if count(plain) != count(slid) {
				t.Fatalf("length changed: %d -> %d for %q / %q", count(plain), count(slid), a, b)
			}
		}
	}
}

func TestIndentOf(t *testing.T) {
	for s, want := range map[string]int{"x": 0, "  x": 2, "\tx": 8, "  \tx": 8, "": -1, "   ": -1, "\t\n LF": -1, "  y\nLF": 2} {
		if got := indentOf(s); got != want {
			t.Errorf("indentOf(%q) = %d, want %d", s, got, want)
		}
	}
}
