package diff

import (
	"math/rand"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"
)

// marked renders spans as text with [brackets] around changed parts.
func marked(s string, spans []Span) string {
	var b strings.Builder
	prev := 0
	for _, sp := range spans {
		b.WriteString(s[prev:sp.Start])
		b.WriteString("[" + s[sp.Start:sp.End] + "]")
		prev = sp.End
	}
	b.WriteString(s[prev:])
	return b.String()
}

func TestIntraline(t *testing.T) {
	tests := []struct {
		g                   Granularity
		left, right         string
		wantLeft, wantRight string
	}{
		{Words, "the quick brown fox", "the slow brown fox", "the [quick] brown fox", "the [slow] brown fox"},
		{Words, "x := compute(a, b)", "x := compute(a, c)", "x := compute(a, [b])", "x := compute(a, [c])"},
		// Changes separated only by whitespace merge into one span.
		{Words, "a b c", "x y z", "[a b c]", "[x y z]"},
		{Words, "return x+y", "return x + y", "return x+y", "return x[ ]+[ ]y"},
		{Words, "", "added", "", "[added]"},
		{Words, "removed", "", "[removed]", ""},
		{Words, "same", "same", "same", "same"},
		// Multi-byte text: spans are byte offsets on rune boundaries.
		{Words, "héllo wörld", "héllo world", "héllo [wörld]", "héllo [world]"},
		{Chars, "color", "colour", "color", "colo[u]r"},
		{Chars, "wörld", "world", "w[ö]rld", "w[o]rld"},
		{Words, "Hello World", "hello  world", "[Hello World]", "[hello  world]"},
	}
	for _, tt := range tests {
		l, r := Intraline(tt.left, tt.right, tt.g)
		if gotL, gotR := marked(tt.left, l), marked(tt.right, r); gotL != tt.wantLeft || gotR != tt.wantRight {
			t.Errorf("%v %q | %q:\n got  %q | %q\n want %q | %q", tt.g, tt.left, tt.right, gotL, gotR, tt.wantLeft, tt.wantRight)
		}
	}
}

func TestIntralineLongLines(t *testing.T) {
	a := strings.Repeat("a", maxIntralineBytes)
	b := a + "b"
	l, r := Intraline(a, b, Chars)
	if !reflect.DeepEqual(l, []Span{{0, len(a)}}) || !reflect.DeepEqual(r, []Span{{0, len(b)}}) {
		t.Errorf("long lines not highlighted whole: %v %v", l, r)
	}
}

// Spans must be sorted, non-empty, non-overlapping, in bounds and on rune
// boundaries, and the text outside them must be equal on both sides apart
// from whitespace (changes separated only by whitespace are merged).
func TestIntralineRandom(t *testing.T) {
	r := rand.New(rand.NewSource(5))
	alphabet := []string{"a", "b", "é", " ", "_", "(", "1", "ü", "  "}
	gen := func() string {
		var b strings.Builder
		for i := r.Intn(30); i > 0; i-- {
			b.WriteString(alphabet[r.Intn(len(alphabet))])
		}
		return b.String()
	}
	outside := func(s string, spans []Span) string {
		var b strings.Builder
		prev := 0
		for _, sp := range spans {
			b.WriteString(s[prev:sp.Start])
			prev = sp.End
		}
		b.WriteString(s[prev:])
		return strings.Join(strings.Fields(b.String()), "")
	}
	for iter := 0; iter < 5000; iter++ {
		a, b := gen(), gen()
		g := Granularity(iter % 2)
		l, rr := Intraline(a, b, g)
		for _, side := range []struct {
			s     string
			spans []Span
		}{{a, l}, {b, rr}} {
			prev := 0
			for _, sp := range side.spans {
				if sp.Start < prev || sp.End <= sp.Start || sp.End > len(side.s) ||
					!utf8.RuneStart(side.s[sp.Start]) || (sp.End < len(side.s) && !utf8.RuneStart(side.s[sp.End])) {
					t.Fatalf("%v: bad spans %v for %q (vs %q)", g, side.spans, side.s, a+"|"+b)
				}
				prev = sp.End
			}
		}
		if outside(a, l) != outside(b, rr) {
			t.Fatalf("%v: unhighlighted text differs:\n %q -> %q\n %q -> %q", g, a, marked(a, l), b, marked(b, rr))
		}
	}
}

func TestAddIntraline(t *testing.T) {
	a := split("same,old value,gone")
	b := split("same,new value,NEW")
	rows := Align(Lines(a, b), a, b)
	AddIntraline(rows, Words)
	for _, row := range rows {
		switch {
		case row.Kind == RowSame && (row.LeftSpans != nil || row.RightSpans != nil):
			t.Errorf("same row got spans: %+v", row)
		case row.Kind == RowChanged && row.Left.Text == "old value":
			if marked(row.Left.Text, row.LeftSpans) != "[old] value" || marked(row.Right.Text, row.RightSpans) != "[new] value" {
				t.Errorf("changed row spans: %+v", row)
			}
		}
	}
}

func TestParseGranularity(t *testing.T) {
	for _, g := range []Granularity{Words, Chars} {
		if got, err := ParseGranularity(g.String()); err != nil || got != g {
			t.Errorf("ParseGranularity(%q) = %v, %v", g, got, err)
		}
	}
	if _, err := ParseGranularity("line"); err == nil {
		t.Error("ParseGranularity(line) succeeded")
	}
}

func TestHunks(t *testing.T) {
	r := func(k RowKind, unimportant bool) AlignedRow { return AlignedRow{Kind: k, Unimportant: unimportant} }
	rows := []AlignedRow{
		r(RowSame, false),
		r(RowChanged, false), r(RowLeftOnly, false), // hunk 0: rows 1-2
		r(RowSame, false),
		r(RowSame, true), r(RowRightOnly, true), // hunk 1: rows 4-5, all unimportant
		r(RowSame, false),
		r(RowLeftOnly, true), r(RowChanged, false), // hunk 2: rows 7-8, mixed
	}
	want := []Hunk{{1, 3, false}, {4, 6, true}, {7, 9, false}}
	if got := Hunks(rows); !reflect.DeepEqual(got, want) {
		t.Errorf("Hunks = %+v, want %+v", got, want)
	}
	if got := Hunks(rows[:1]); got != nil {
		t.Errorf("no differences: Hunks = %+v", got)
	}
}
