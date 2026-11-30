package convert

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func TestSplit(t *testing.T) {
	cases := map[string][]string{
		`pdftotext -layout {file} -`:    {"pdftotext", "-layout", "{file}", "-"},
		`sh -c "tr a-z A-Z < \"$1\"" x`: {"sh", "-c", `tr a-z A-Z < "$1"`, "x"},
		`  a   'b c'  d\ e `:            {"a", "b c", "d e"},
		`x ''`:                          {"x", ""},
	}
	for in, want := range cases {
		got, err := Split(in)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("Split(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{`a "b`, "   "} {
		if _, err := Split(bad); err == nil {
			t.Errorf("Split(%q): no error", bad)
		}
	}
}

func TestArgsAndMatch(t *testing.T) {
	c := Converter{Name: "pdf", Patterns: []string{"*.PDF"}, Command: "pdftotext {file} -"}
	args, _ := c.Args("/tmp/my file.pdf")
	if !reflect.DeepEqual(args, []string{"pdftotext", "/tmp/my file.pdf", "-"}) {
		t.Errorf("args %q", args)
	}
	args, _ = Converter{Command: "cat"}.Args("/x")
	if !reflect.DeepEqual(args, []string{"cat", "/x"}) {
		t.Errorf("appended %q", args)
	}
	list := []Converter{{Name: "empty", Patterns: []string{"*"}}, c}
	if m := Match(list, "/a/B.pdf"); m == nil || m.Name != "pdf" {
		t.Errorf("match %v", m)
	}
	if m := Match(list, "/a/b.txt"); m != nil {
		t.Errorf("matched %v", m)
	}
}

func TestRun(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses sh")
	}
	f := filepath.Join(t.TempDir(), "in.txt")
	os.WriteFile(f, []byte("hello\n"), 0o644)
	out, err := Converter{Name: "upper", Command: `sh -c 'tr a-z A-Z < "$0"' {file}`}.Run(context.Background(), f)
	if err != nil || string(out) != "HELLO\n" {
		t.Fatalf("out %q, %v", out, err)
	}
	_, err = Converter{Name: "fail", Command: `sh -c 'echo broken >&2; exit 3'`}.Run(context.Background(), f)
	if err == nil || !strings.Contains(err.Error(), "broken") {
		t.Errorf("failure: %v", err)
	}
	_, err = Converter{Name: "missing", Command: "no-such-program-gocompare"}.Run(context.Background(), f)
	if err == nil {
		t.Error("missing program: no error")
	}
}
