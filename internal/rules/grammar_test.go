package rules

import (
	"reflect"
	"regexp"
	"strings"
	"testing"

	"compare/internal/diff"
	"compare/internal/textio"
)

func TestStripComments(t *testing.T) {
	cases := []struct {
		grammar string
		in      string
		want    string
	}{
		{"go", "x := 1 // set x", "x := 1"},
		{"go", `s := "// not a comment" // but this is`, `s := "// not a comment"`},
		{"go", "a /* inline */ + b", "a + b"},
		{"go", "f(a,/*x*/b)", "f(a,b)"},
		{"go", "int/*x*/y", "int y"},
		{"go", "/* start\nmiddle\nend */ code", "\n\n code"},
		{"go", "r := `raw // kept\nstill raw /* kept */`\n// gone", "r := `raw // kept\nstill raw /* kept */`\n"},
		{"go", `c := '"' // quote`, `c := '"'`},
		{"go", `s := "esc \" // in string" // out`, `s := "esc \" // in string"`},
		{"python", "x = 1  # note\n'''doc # not a comment\nstill doc'''\ny = '#' # c", "x = 1\n'''doc # not a comment\nstill doc'''\ny = '#'"},
		{"xml", "<a><!-- c --></a>\n<!-- multi\nline -->x", "<a></a>\n\nx"},
		{"sql", "select 1 -- one\n/* x */select 2", "select 1\nselect 2"},
		{"hash", "key: 'a#b' # note", "key: 'a#b'"},
		{"json", `{"a": "// x"}`, `{"a": "// x"}`},
		{"", "x // y", "x // y"},
	}
	for _, c := range cases {
		got, _ := StripComments(strings.Split(c.in, "\n"), c.grammar)
		if strings.Join(got, "\n") != c.want {
			t.Errorf("%s %q:\n got %q\nwant %q", c.grammar, c.in, strings.Join(got, "\n"), c.want)
		}
	}
}

func file(text string) *textio.File {
	f, _ := textio.Decode([]byte(text), textio.Options{})
	return f
}

func compare(t *testing.T, a, b string, rs RuleSet) []diff.AlignedRow {
	t.Helper()
	lf, rf := file(a), file(b)
	lin, err := BuildInput(lf, &rs, Left)
	if err != nil {
		t.Fatal(err)
	}
	rin, err := BuildInput(rf, &rs, Right)
	if err != nil {
		t.Fatal(err)
	}
	ops, err := diff.Compare(lin, rin, diff.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return diff.Align(ops, lf.Lines, rf.Lines)
}

// summary lists each row as "kind" plus "~" when unimportant.
func summary(rows []diff.AlignedRow) []string {
	var out []string
	for _, r := range rows {
		s := r.Kind.String()
		if r.Unimportant {
			s += "~"
		}
		out = append(out, s)
	}
	return out
}

func TestCommentsUnimportant(t *testing.T) {
	a := "x := 1 // old note\n// only a comment\ny := 2\n"
	b := "x := 1 // new note\ny := 2\nz := 3 /* added */\n"
	rs := RuleSet{Grammar: "go", CommentsUnimportant: true}
	got := summary(compare(t, a, b, rs))
	want := []string{"same~", "left-only~", "same", "right-only"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	// Without the rule, comments are code.
	got = summary(compare(t, a, b, RuleSet{Grammar: "go"}))
	if reflect.DeepEqual(got, want) {
		t.Errorf("comments ignored without the rule: %v", got)
	}
}

func TestIgnorePatterns(t *testing.T) {
	a := "2026-01-01 10:00:00 started\nid=123 done\n"
	b := "2026-11-29 23:59:59 started\nid=987 done\n"
	rs := RuleSet{Ignore: []*regexp.Regexp{regexp.MustCompile(`\d{4}-\d\d-\d\d \d\d:\d\d:\d\d`), regexp.MustCompile(`id=\d+`)}}
	if got := summary(compare(t, a, b, rs)); !reflect.DeepEqual(got, []string{"same~", "same~"}) {
		t.Errorf("got %v", got)
	}
	// A line that is only a timestamp may come and go.
	a2 := "start\n2026-01-01 10:00:00\nend\n"
	b2 := "start\nend\n"
	if got := summary(compare(t, a2, b2, rs)); !reflect.DeepEqual(got, []string{"same", "left-only~", "same"}) {
		t.Errorf("timestamp line: %v", got)
	}
	if _, err := CompilePatterns([]string{"ok", "("}); err == nil || !strings.Contains(err.Error(), "pattern 2") {
		t.Errorf("bad pattern: %v", err)
	}
}

func TestReplacements(t *testing.T) {
	a := "oldName := 1\nuse(oldName)\nother\n"
	b := "newName := 1\nuse(newName)\nOTHER\n"
	rs := RuleSet{Replacements: []Replacement{{Left: "oldName", Right: "newName"}}}
	if got := summary(compare(t, a, b, rs)); !reflect.DeepEqual(got, []string{"same~", "same~", "changed"}) {
		t.Errorf("plain: %v", got)
	}
	// Each side only replaces its own pattern.
	if got := summary(compare(t, b, a, rs)); reflect.DeepEqual(got[0], "same~") {
		t.Errorf("reversed should differ: %v", got)
	}
	rs = RuleSet{Replacements: []Replacement{{Left: `v(\d+)\.0`, Right: `version-\d+`, Regex: true}}}
	if got := summary(compare(t, "use v1.0\n", "use version-7\n", rs)); !reflect.DeepEqual(got, []string{"same~"}) {
		t.Errorf("regex: %v", got)
	}
	if err := ValidateReplacements([]Replacement{{Left: "(", Right: "x", Regex: true}}); err == nil {
		t.Error("bad regex accepted")
	}
	if err := ValidateReplacements([]Replacement{{Left: "(", Right: "x"}}); err != nil {
		t.Errorf("plain text with ( rejected: %v", err)
	}
}

func TestMatchType(t *testing.T) {
	types := BuiltinTypes()
	for name, want := range map[string]string{
		"/x/main.go": "Go", `C:\src\App.TSX`: "JavaScript/TypeScript", "Makefile": "Shell/YAML/TOML",
		"data.json": "JSON", "notes.txt": "",
	} {
		ft := MatchType(types, name)
		got := ""
		if ft != nil {
			got = ft.Name
		}
		if got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
	for _, ft := range types {
		if !ValidGrammar(ft.Grammar) {
			t.Errorf("%s: unknown grammar %q", ft.Name, ft.Grammar)
		}
	}
}
