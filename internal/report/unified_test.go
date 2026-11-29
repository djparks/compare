package report

import (
	"bytes"
	"strings"
	"testing"

	"compare/internal/diff"
	"compare/internal/textio"
)

func side(name, text string, final bool) Side {
	var lines []string
	if text != "" {
		lines = strings.Split(text, ",")
	}
	eols := make([]textio.EOL, len(lines))
	for i := range eols {
		eols[i] = textio.LF
	}
	if !final && len(eols) > 0 {
		eols[len(eols)-1] = textio.EOLNone
	}
	return Side{Name: name, Lines: lines, EOLs: eols}
}

// Expected outputs were produced with diff -u on macOS and checked by hand.
func TestWriteUnified(t *testing.T) {
	tests := []struct {
		name    string
		a, b    Side
		context int
		want    string
	}{
		{
			name: "identical",
			a:    side("a", "x,y", true),
			b:    side("b", "x,y", true),
			want: "",
		},
		{
			name:    "single change",
			a:       side("a", "Gibberish,1,2,3,4", true),
			b:       side("b", "Gibberish,1,2,5,4", true),
			context: 3,
			want: `--- a
+++ b
@@ -1,5 +1,5 @@
 Gibberish
 1
 2
-3
+5
 4
`,
		},
		{
			name:    "two hunks",
			a:       side("a", "1,2,3,4,5,6,7,8,9,10", true),
			b:       side("b", "1,X,3,4,5,6,7,8,Y,10", true),
			context: 1,
			want: `--- a
+++ b
@@ -1,3 +1,3 @@
 1
-2
+X
 3
@@ -8,3 +8,3 @@
 8
-9
+Y
 10
`,
		},
		{
			name:    "close changes merge",
			a:       side("a", "1,2,3,4,5", true),
			b:       side("b", "X,2,3,4,Y", true),
			context: 2,
			want: `--- a
+++ b
@@ -1,5 +1,5 @@
-1
+X
 2
 3
 4
-5
+Y
`,
		},
		{
			name: "from empty",
			a:    side("a", "", true),
			b:    side("b", "x,y", true),
			want: `--- a
+++ b
@@ -0,0 +1,2 @@
+x
+y
`,
		},
		{
			name: "no final newline",
			a:    side("a", "a,b", false),
			b:    side("b", "a,c", true),
			want: `--- a
+++ b
@@ -1,2 +1,2 @@
 a
-b
\ No newline at end of file
+c
`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := tt.context
			if ctx == 0 {
				ctx = 3
			}
			ops := diff.Lines(tt.a.Lines, tt.b.Lines)
			var buf bytes.Buffer
			if err := WriteUnified(&buf, tt.a, tt.b, ops, ctx); err != nil {
				t.Fatal(err)
			}
			if got := buf.String(); got != tt.want {
				t.Errorf("got:\n%s\nwant:\n%s", got, tt.want)
			}
		})
	}
}

// Each line is written with its own terminator, so a patch for a CRLF file
// keeps its CRLFs (as GNU diff does).
func TestWriteUnifiedCRLF(t *testing.T) {
	a := Side{Name: "a", Lines: []string{"x", "y"}, EOLs: []textio.EOL{textio.CRLF, textio.CRLF}}
	b := Side{Name: "b", Lines: []string{"x", "z"}, EOLs: []textio.EOL{textio.CRLF, textio.CRLF}}
	var buf bytes.Buffer
	if err := WriteUnified(&buf, a, b, diff.Lines(a.Lines, b.Lines), 3); err != nil {
		t.Fatal(err)
	}
	want := "--- a\n+++ b\n@@ -1,2 +1,2 @@\n x\r\n-y\r\n+z\r\n"
	if got := buf.String(); got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
}

// A hunk made only of Minor changes (ignored blank lines) is not printed,
// like diff -B; Minor changes inside a real hunk are.
func TestWriteUnifiedMinor(t *testing.T) {
	a := side("a", "1,2,3,4,5,6,7,8,9,x", true)
	b := side("b", "1,,2,3,4,5,6,7,8,9,y", true)
	skipB := make([]bool, len(b.Lines))
	skipB[1] = true
	ops, err := diff.Compare(diff.Input{Keys: a.Lines}, diff.Input{Keys: b.Lines, Skip: skipB}, diff.Options{})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := WriteUnified(&buf, a, b, ops, 1); err != nil {
		t.Fatal(err)
	}
	want := "--- a\n+++ b\n@@ -9,2 +10,2 @@\n 9\n-x\n+y\n"
	if got := buf.String(); got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}

	// Only a minor change: nothing to print.
	ops, _ = diff.Compare(diff.Input{Keys: a.Lines[:9]}, diff.Input{Keys: b.Lines[:10], Skip: skipB[:10]}, diff.Options{})
	buf.Reset()
	WriteUnified(&buf, a, b, ops, 3)
	if buf.Len() != 0 {
		t.Errorf("minor-only diff printed:\n%s", buf.String())
	}
}
