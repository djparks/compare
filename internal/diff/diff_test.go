package diff

import (
	"fmt"
	"math/rand"
	"reflect"
	"strings"
	"testing"
	"time"
)

// apply rebuilds both sides from an edit script so tests can check that the
// script is a faithful description of the inputs.
func apply(t testing.TB, ops []Op, a, b []string) {
	t.Helper()
	var gotA, gotB []string
	ai, bi := 0, 0
	for _, op := range ops {
		switch op.Kind {
		case OpEqual:
			if op.A != ai || op.B != bi {
				t.Fatalf("equal op at (%d,%d), want (%d,%d)", op.A, op.B, ai, bi)
			}
			if a[op.A] != b[op.B] {
				t.Fatalf("equal op pairs %q with %q", a[op.A], b[op.B])
			}
			gotA, gotB = append(gotA, a[op.A]), append(gotB, b[op.B])
			ai, bi = ai+1, bi+1
		case OpDelete:
			if op.A != ai {
				t.Fatalf("delete op at A=%d, want %d", op.A, ai)
			}
			gotA = append(gotA, a[op.A])
			ai++
		case OpInsert:
			if op.B != bi {
				t.Fatalf("insert op at B=%d, want %d", op.B, bi)
			}
			gotB = append(gotB, b[op.B])
			bi++
		}
	}
	if !reflect.DeepEqual(nilIfEmpty(gotA), nilIfEmpty(a)) || !reflect.DeepEqual(nilIfEmpty(gotB), nilIfEmpty(b)) {
		t.Fatalf("ops do not reproduce inputs\n a=%q\n b=%q\n ops=%v", a, b, ops)
	}
}

func nilIfEmpty(s []string) []string {
	if len(s) == 0 {
		return nil
	}
	return s
}

func editCount(ops []Op) int {
	n := 0
	for _, op := range ops {
		if op.Kind != OpEqual {
			n++
		}
	}
	return n
}

func split(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, ",")
}

func TestLines(t *testing.T) {
	tests := []struct {
		a, b  string
		edits int // minimal edit distance
	}{
		{"", "", 0},
		{"a", "", 1},
		{"", "a", 1},
		{"a,b,c", "a,b,c", 0},
		{"a,b,c", "a,x,c", 2},
		{"a,b,c,a,b,b,a", "c,b,a,b,a,c", 5}, // the example from Myers' paper
		{"a,b,c", "c,b,a", 4},
		{"x,a,b,c", "a,b,c,x", 2},
	}
	for _, tt := range tests {
		t.Run(tt.a+"|"+tt.b, func(t *testing.T) {
			a, b := split(tt.a), split(tt.b)
			ops := Lines(a, b)
			apply(t, ops, a, b)
			if got := editCount(ops); got != tt.edits {
				t.Errorf("edits = %d, want %d (ops %v)", got, tt.edits, ops)
			}
		})
	}
}

func TestLinesDeletesBeforeInserts(t *testing.T) {
	ops := Lines(split("a,b,c,d"), split("a,x,y,d"))
	want := []OpKind{OpEqual, OpDelete, OpDelete, OpInsert, OpInsert, OpEqual}
	var got []OpKind
	for _, op := range ops {
		got = append(got, op.Kind)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("kinds = %v, want %v", got, want)
	}
}

func TestLinesRandom(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	gen := func() []string {
		s := make([]string, r.Intn(30))
		for i := range s {
			s[i] = string(rune('a' + r.Intn(4)))
		}
		return s
	}
	for i := 0; i < 2000; i++ {
		a, b := gen(), gen()
		ops := Lines(a, b)
		apply(t, ops, a, b)
		// Minimal means edits == n + m - 2·LCS. The quadratic dynamic-programming
		// LCS is the reference.
		if got, want := editCount(ops), len(a)+len(b)-2*lcsLen(a, b); got != want {
			t.Fatalf("not minimal: %d edits, want %d\n a=%q\n b=%q", got, want, a, b)
		}
	}
}

func lcsLen(a, b []string) int {
	prev, cur := make([]int, len(b)+1), make([]int, len(b)+1)
	for i := 1; i <= len(a); i++ {
		for j := 1; j <= len(b); j++ {
			if a[i-1] == b[j-1] {
				cur[j] = prev[j-1] + 1
			} else {
				cur[j] = max(prev[j], cur[j-1])
			}
		}
		prev, cur = cur, prev
	}
	return prev[len(b)]
}

func FuzzLines(f *testing.F) {
	f.Add("a\nb\nc", "a\nc\nd")
	f.Add("", "x")
	f.Fuzz(func(t *testing.T, sa, sb string) {
		a, b := strings.Split(sa, "\n"), strings.Split(sb, "\n")
		if len(a)+len(b) > 2000 {
			t.Skip()
		}
		apply(t, Lines(a, b), a, b)
		ops, err := Compare(Input{Keys: a}, Input{Keys: b}, Options{Algorithm: Histogram})
		if err != nil {
			t.Fatal(err)
		}
		apply(t, ops, a, b)
	})
}

// Histogram isn't always minimal, but its script must always reproduce both
// inputs. Small alphabets make lots of repeated lines, which exercises the
// fallback to Myers; larger ones exercise the anchoring.
func TestHistogramRandom(t *testing.T) {
	r := rand.New(rand.NewSource(4))
	for iter := 0; iter < 3000; iter++ {
		alphabet := []int{2, 5, 30, 200}[iter%4]
		gen := func() []string {
			s := make([]string, r.Intn(60))
			for i := range s {
				s[i] = fmt.Sprint(r.Intn(alphabet))
			}
			return s
		}
		a, b := gen(), gen()
		ops, err := Compare(Input{Keys: a}, Input{Keys: b}, Options{Algorithm: Histogram})
		if err != nil {
			t.Fatal(err)
		}
		apply(t, ops, a, b)
		// Never worse than replacing everything, and never "better" than minimal.
		if n := editCount(ops); n > len(a)+len(b) || n < len(a)+len(b)-2*lcsLen(a, b) {
			t.Fatalf("edit count %d out of range", n)
		}
	}
}

// Many repeats of the same line exceed maxChain, so histogram must fall back
// to Myers rather than give up.
func TestHistogramCommonLines(t *testing.T) {
	a := make([]string, 300)
	b := make([]string, 300)
	for i := range a {
		a[i], b[i] = "x", "x"
	}
	b[150] = "y"
	ops, _ := Compare(Input{Keys: a}, Input{Keys: b}, Options{Algorithm: Histogram})
	apply(t, ops, a, b)
	if editCount(ops) != 2 {
		t.Errorf("edits = %d, want 2", editCount(ops))
	}
}

// The readability case found while testing "gocompare diff -b": two minimal
// diffs exist, and Myers matches a blank line where histogram keeps the
// closing brace matched, as diff(1) and git do. (Keys are already
// whitespace-normalized, as rules.Input would produce for -b.)
func TestHistogramReadability(t *testing.T) {
	a := []string{"func Main() {", " x := 1", "", " y = 2", " return x+y", "}", "", "", "END", "zeta"}
	b := []string{"func main() {", " x := 1", " y = 2", "", " return x + y", "}", "END", "Zeta"}
	braceMatched := func(alg Algorithm) bool {
		ops, err := Compare(Input{Keys: a}, Input{Keys: b}, Options{Algorithm: alg})
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range Align(ops, a, b) {
			if row.Kind == RowSame && row.Left.Text == "}" {
				return true
			}
		}
		return false
	}
	if !braceMatched(Histogram) {
		t.Error("histogram: closing brace not matched")
	}
	if braceMatched(Myers) {
		t.Log("Myers now matches the brace too; the readability example no longer distinguishes them")
	}
}

func TestParseAlgorithm(t *testing.T) {
	for _, alg := range []Algorithm{Myers, Histogram} {
		if got, err := ParseAlgorithm(alg.String()); err != nil || got != alg {
			t.Errorf("ParseAlgorithm(%q) = %v, %v", alg, got, err)
		}
	}
	if _, err := ParseAlgorithm("patience"); err == nil {
		t.Error("ParseAlgorithm(patience) succeeded")
	}
}

// TestAlignBeyondCompareExample is the example from the Beyond Compare
// Isolate screenshots: line 4 is paired as a changed row.
func TestAlignBeyondCompareExample(t *testing.T) {
	a := split("Gibberish,1,2,3,4")
	b := split("Gibberish,1,2,5,4")
	rows := Align(Lines(a, b), a, b)
	var got []string
	for _, r := range rows {
		got = append(got, fmt.Sprintf("%s %s|%s", r.Kind, text(r.Left), text(r.Right)))
	}
	want := []string{
		"same Gibberish|Gibberish",
		"same 1|1",
		"same 2|2",
		"changed 3|5",
		"same 4|4",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("rows:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestAlignUnevenHunk(t *testing.T) {
	a := split("a,d1,d2,d3,z")
	b := split("a,i1,z")
	rows := Align(Lines(a, b), a, b)
	wantKinds := []RowKind{RowSame, RowChanged, RowLeftOnly, RowLeftOnly, RowSame}
	for i, r := range rows {
		if r.Kind != wantKinds[i] {
			t.Errorf("row %d kind = %s, want %s", i, r.Kind, wantKinds[i])
		}
	}
	if rows[2].Right != nil || rows[2].Left.Num != 3 {
		t.Errorf("row 2 = %+v, want left line 3 with right filler", rows[2])
	}
}

func TestRowKindText(t *testing.T) {
	for k := RowSame; k <= RowRightOnly; k++ {
		b, _ := k.MarshalText()
		var back RowKind
		if err := back.UnmarshalText(b); err != nil || back != k {
			t.Errorf("round trip %v: got %v, %v", k, back, err)
		}
	}
}

func text(l *Line) string {
	if l == nil {
		return "<filler>"
	}
	return l.Text
}

// BenchmarkLinesManyDiffs has thousands of change blocks spread through the
// file, like the 100k spike sample: a large edit distance D. This is the case
// where O(D²) memory hurts.
func BenchmarkLinesManyDiffs(b *testing.B) {
	const n = 100_000
	left := make([]string, n)
	right := make([]string, 0, n+n/10)
	for i := range left {
		left[i] = fmt.Sprintf("line %d", i)
		switch {
		case i%97 == 0: // deleted on the right
		case i%131 == 0: // extra lines inserted on the right
			right = append(right, left[i], "ins 1", "ins 2", "ins 3")
		case i%50 == 0:
			right = append(right, "changed")
		default:
			right = append(right, left[i])
		}
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		Lines(left, right)
	}
}

func BenchmarkLines(b *testing.B) {
	for _, n := range []int{1_000, 100_000} {
		r := rand.New(rand.NewSource(1))
		left := make([]string, n)
		for i := range left {
			left[i] = fmt.Sprintf("line %d", i)
		}
		right := append([]string(nil), left...)
		for i := 0; i < n/100; i++ { // ~1% of lines changed
			right[r.Intn(n)] = "changed"
		}
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				Lines(left, right)
			}
		})
	}
}

// regularEdits is a file with a changed line every `every` lines, each
// change unique: many equally good blocks to anchor on.
func regularEdits(n, every int) (a, b []string) {
	a, b = make([]string, n), make([]string, n)
	for i := range a {
		a[i] = fmt.Sprintf("line %06d the quick brown fox", i)
		b[i] = a[i]
		if i%every == 0 {
			b[i] = strings.Replace(b[i], "quick", "slow", 1)
		}
	}
	return a, b
}

// Histogram must not go quadratic when many anchor candidates tie: always
// taking the first one peeled off one block per recursion (432 ms at 200k
// lines; about 25 ms now). The limit is generous so slow CI machines and
// the race detector pass, while the old behaviour (seconds under -race)
// fails.
func TestHistogramManyEqualBlocks(t *testing.T) {
	if testing.Short() {
		t.Skip("timing test")
	}
	a, b := regularEdits(200_000, 100)
	start := time.Now()
	ops, err := Compare(Input{Keys: a}, Input{Keys: b}, Options{Algorithm: Histogram})
	took := time.Since(start)
	if err != nil {
		t.Fatal(err)
	}
	apply(t, ops, a, b)
	changes := 0
	for _, op := range ops {
		if op.Kind != OpEqual {
			changes++
		}
	}
	if changes != 2*2000 { // each changed line is one delete plus one insert
		t.Errorf("%d changed ops, want %d (not minimal)", changes, 2*2000)
	}
	if took > 2*time.Second {
		t.Errorf("histogram took %v on 200k lines with regular edits", took)
	}
}

func BenchmarkHistogramManyEqualBlocks(b *testing.B) {
	left, right := regularEdits(100_000, 100)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = Compare(Input{Keys: left}, Input{Keys: right}, Options{Algorithm: Histogram})
	}
}
