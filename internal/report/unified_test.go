package report

import (
	"bytes"
	"strings"
	"testing"

	"compare/internal/diff"
)

func side(name, text string, final bool) Side {
	var lines []string
	if text != "" {
		lines = strings.Split(text, ",")
	}
	return Side{Name: name, Lines: lines, FinalNewline: final}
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
