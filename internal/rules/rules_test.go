package rules

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"golang.org/x/text/cases"

	"compare/internal/diff"
	"compare/internal/textio"
)

func TestKey(t *testing.T) {
	tests := []struct {
		opts Options
		a, b string
		same bool
	}{
		{Options{}, "abc", "abc", true},
		{Options{}, "abc", "ABC", false},
		{Options{IgnoreCase: true}, "Straße", "STRASSE", true}, // full Unicode folding
		{Options{IgnoreLeadingSpace: true}, "  x = 1", "\tx = 1", true},
		{Options{IgnoreLeadingSpace: true}, "x = 1 ", "x = 1", false},
		{Options{IgnoreTrailingSpace: true}, "x = 1 \t", "x = 1", true},
		{Options{IgnoreTrailingSpace: true}, " x", "x", false},
		{Options{IgnoreSpaceChange: true}, "x  =\t1", "x = 1", true},
		{Options{IgnoreSpaceChange: true}, "x = 1   ", "x = 1", true},
		{Options{IgnoreSpaceChange: true}, "x=1", "x = 1", false}, // -b keeps "some" vs "none"
		{Options{IgnoreSpaceChange: true}, "  x", "x", false},
		{Options{IgnoreSpaceChange: true, IgnoreLeadingSpace: true}, "  x", "x", true},
		{Options{IgnoreAllSpace: true}, "x=1", " x = 1 ", true},
		{Options{IgnoreAllSpace: true, IgnoreCase: true}, "If X", "if\tx", true},
	}
	for _, tt := range tests {
		fold := cases.Fold()
		ka, kb := Key(tt.a, tt.opts, fold), Key(tt.b, tt.opts, fold)
		if (ka == kb) != tt.same {
			t.Errorf("%+v: Key(%q)=%q, Key(%q)=%q; same=%v, want %v", tt.opts, tt.a, ka, tt.b, kb, ka == kb, tt.same)
		}
	}
}

func load(t *testing.T, s string) *textio.File {
	t.Helper()
	f, err := textio.Decode([]byte(s), textio.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestLineEndings(t *testing.T) {
	lf, crlf := load(t, "a\nb\n"), load(t, "a\r\nb\r\n")
	noFinal := load(t, "a\nb")

	if SameContent(Input(lf, Options{}), Input(crlf, Options{})) {
		t.Error("LF vs CRLF equal without IgnoreLineEndings")
	}
	if SameContent(Input(lf, Options{}), Input(noFinal, Options{})) {
		t.Error("missing final newline equal without IgnoreLineEndings")
	}
	o := Options{IgnoreLineEndings: true}
	if !SameContent(Input(lf, o), Input(crlf, o)) || !SameContent(Input(lf, o), Input(noFinal, o)) {
		t.Error("line endings not ignored with IgnoreLineEndings")
	}
}

func rows(t *testing.T, left, right string, o Options) (bool, []string) {
	t.Helper()
	l, r := load(t, left), load(t, right)
	li, ri := Input(l, o), Input(r, o)
	ops, err := diff.Compare(li, ri, diff.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := diff.Identical(ops), SameContent(li, ri); got != want {
		t.Fatalf("Identical(ops)=%v but SameContent=%v", got, want)
	}
	var out []string
	for _, row := range diff.Align(ops, l.Lines, r.Lines) {
		lt, rt := "-", "-"
		if row.Left != nil {
			lt = row.Left.Text
		}
		if row.Right != nil {
			rt = row.Right.Text
		}
		s := fmt.Sprintf("%s %q|%q", row.Kind, lt, rt)
		if row.Unimportant {
			s += " (unimportant)"
		}
		out = append(out, s)
	}
	return diff.Identical(ops), out
}

func TestBlankLines(t *testing.T) {
	left := "a\n\nb\nc\n"
	right := "a\nb\n\n\nc\n"

	same, got := rows(t, left, right, Options{})
	if same {
		t.Errorf("identical without IgnoreBlankLines: %q", got)
	}

	same, got = rows(t, left, right, Options{IgnoreBlankLines: true})
	want := []string{
		`same "a"|"a"`,
		`left-only ""|"-" (unimportant)`,
		`same "b"|"b"`,
		`right-only "-"|"" (unimportant)`,
		`right-only "-"|"" (unimportant)`,
		`same "c"|"c"`,
	}
	if !same || !reflect.DeepEqual(got, want) {
		t.Errorf("same=%v rows:\n%s\nwant:\n%s", same, strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// Blank lines that line up on both sides still pair as same rows, and a
// real change next to blank lines is still a change.
func TestBlankLinesWithRealChange(t *testing.T) {
	same, got := rows(t, "a\n\nx\n\nb\n", "a\n\ny\nb\n", Options{IgnoreBlankLines: true})
	want := []string{
		`same "a"|"a"`,
		`same ""|""`,
		`changed "x"|"y"`,
		`left-only ""|"-" (unimportant)`,
		`same "b"|"b"`,
	}
	if same || !reflect.DeepEqual(got, want) {
		t.Errorf("same=%v rows:\n%s\nwant:\n%s", same, strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestIgnoredDifferencesAreUnimportant(t *testing.T) {
	same, got := rows(t, "Hello World\nx\n", "hello  world\nx\n",
		Options{IgnoreCase: true, IgnoreSpaceChange: true})
	want := []string{`same "Hello World"|"hello  world" (unimportant)`, `same "x"|"x"`}
	if !same || !reflect.DeepEqual(got, want) {
		t.Errorf("same=%v rows:\n%s", same, strings.Join(got, "\n"))
	}
}

func TestSameContent(t *testing.T) {
	in := func(keys string, skip ...int) diff.Input {
		i := diff.Input{Keys: strings.Split(keys, ",")}
		if keys == "" {
			i.Keys = nil
		}
		if len(skip) > 0 {
			i.Skip = make([]bool, len(i.Keys))
			for _, s := range skip {
				i.Skip[s] = true
			}
		}
		return i
	}
	tests := []struct {
		a, b diff.Input
		want bool
	}{
		{in(""), in(""), true},
		{in("a,b"), in("a,b"), true},
		{in("a,b"), in("a,c"), false},
		{in("a,b"), in("a"), false},
		{in("a,x,b", 1), in("a,b"), true},
		{in("x,a", 0), in("a,y", 1), true},
		{in("x", 0), in(""), true},
	}
	for _, tt := range tests {
		if got := SameContent(tt.a, tt.b); got != tt.want {
			t.Errorf("SameContent(%v, %v) = %v, want %v", tt.a, tt.b, got, tt.want)
		}
	}
}
