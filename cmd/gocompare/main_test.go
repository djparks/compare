package main

import (
	"bytes"
	"flag"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"compare/frontend"
	"compare/internal/session"
	"compare/internal/settings"
)

var update = flag.Bool("update", false, "rewrite golden files in testdata")

func TestDiffExitCodes(t *testing.T) {
	td := "testdata"
	tests := []struct {
		name string
		args []string
		want int
	}{
		{"identical", []string{"diff", td + "/left.txt", td + "/left.txt"}, exitSame},
		{"different", []string{"diff", td + "/left.txt", td + "/right.txt"}, exitDiffer},
		{"missing file", []string{"diff", td + "/left.txt", td + "/nope.txt"}, exitError},
		{"directory", []string{"diff", td, td + "/left.txt"}, exitError},
		{"one arg", []string{"diff", td + "/left.txt"}, exitError},
		{"unknown flag", []string{"--frobnicate"}, exitError},
		{"isolate on identical files", []string{"diff", "-isolate", "left:4", td + "/left.txt", td + "/left.txt"}, exitSame},
		{"isolate range", []string{"diff", "-isolate", "right:2-4", td + "/left.txt", td + "/right.txt"}, exitDiffer},
		{"align", []string{"diff", "-align", "4:4", td + "/left.txt", td + "/right.txt"}, exitDiffer},
		{"align out of range", []string{"diff", "-align", "99:1", td + "/left.txt", td + "/right.txt"}, exitError},
		{"crossing anchors", []string{"diff", "-align", "1:3", "-align", "2:1", td + "/left.txt", td + "/right.txt"}, exitError},
		{"bad align syntax", []string{"diff", "-align", "4", td + "/left.txt", td + "/right.txt"}, exitError},
		{"align blocks", []string{"diff", "-align", "2-4:2-5", td + "/left.txt", td + "/right.txt"}, exitDiffer},
		{"bad block", []string{"diff", "-align", "4-2:1", td + "/left.txt", td + "/right.txt"}, exitError},
		{"bad isolate side", []string{"diff", "-isolate", "middle:4", td + "/left.txt", td + "/right.txt"}, exitError},
		{"bad isolate range", []string{"diff", "-isolate", "left:5-2", td + "/left.txt", td + "/right.txt"}, exitError},
		{"anchored and isolated", []string{"diff", "-align", "4:4", "-isolate", "left:4", td + "/left.txt", td + "/right.txt"}, exitError},
		{"histogram", []string{"diff", "-diff-algorithm", "histogram", td + "/left.txt", td + "/right.txt"}, exitDiffer},
		{"histogram identical", []string{"diff", "-diff-algorithm", "histogram", td + "/left.txt", td + "/left.txt"}, exitSame},
		{"unknown algorithm", []string{"diff", "-diff-algorithm", "patience", td + "/left.txt", td + "/right.txt"}, exitError},
		{"intraline char", []string{"diff", "-json", "-intraline", "char", td + "/left.txt", td + "/right.txt"}, exitDiffer},
		{"intraline none", []string{"diff", "-json", "-intraline", "none", td + "/left.txt", td + "/right.txt"}, exitDiffer},
		{"unknown intraline", []string{"diff", "-intraline", "line", td + "/left.txt", td + "/right.txt"}, exitError},
		{"comment change", []string{"diff", td + "/comment-a.go", td + "/comment-b.go"}, exitDiffer},
		{"comment change, Go rules", []string{"diff", "-type", "auto", td + "/comment-a.go", td + "/comment-b.go"}, exitSame},
		{"comment change, named type", []string{"diff", "-type", "Go", td + "/comment-a.go", td + "/comment-b.go"}, exitSame},
		{"unknown type", []string{"diff", "-type", "Cobol", td + "/comment-a.go", td + "/comment-b.go"}, exitError},
		{"ignore regex", []string{"diff", "-ignore-regex", "//.*", td + "/comment-a.go", td + "/comment-b.go"}, exitSame},
		{"bad regex", []string{"diff", "-ignore-regex", "(", td + "/comment-a.go", td + "/comment-b.go"}, exitError},
		{"replace", []string{"diff", "-replace", "first=second", td + "/comment-a.go", td + "/comment-b.go"}, exitSame},
		{"bad replace", []string{"diff", "-replace", "first", td + "/comment-a.go", td + "/comment-b.go"}, exitError},
		{"indent heuristic", []string{"diff", "-indent-heuristic", td + "/left.txt", td + "/right.txt"}, exitDiffer},
		{"moves", []string{"diff", "-json", "-moves", td + "/left.txt", td + "/right.txt"}, exitDiffer},
		{"folders same", []string{"folders", "../../internal/fsx", "../../internal/fsx"}, exitSame},
		{"folders differ", []string{"folders", "-method", "content", "../../internal/fsx", "../../internal/ui"}, exitDiffer},
		{"folders sync preview", []string{"folders", "-sync", "mirror-right", "../../internal/fsx", "../../internal/ui"}, exitDiffer},
		{"folders bad mode", []string{"folders", "-sync", "sideways", "../../internal/fsx", "../../internal/ui"}, exitError},
		{"folders missing", []string{"folders", td, td + "/nope"}, exitError},
		{"folders one arg", []string{"folders", td}, exitError},
		{"help", []string{"help"}, exitSame},
		{"version", []string{"version"}, exitSame},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			if got := run(tt.args, &out, &errOut); got != tt.want {
				t.Errorf("exit = %d, want %d\nstdout: %s\nstderr: %s", got, tt.want, out.String(), errOut.String())
			}
		})
	}
}

func TestDiffBinary(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.bin"), filepath.Join(dir, "b.bin")
	os.WriteFile(a, []byte("x\x00y"), 0o644)
	os.WriteFile(b, []byte("x\x00z"), 0o644)

	var out bytes.Buffer
	if got := run([]string{"diff", a, b}, &out, &out); got != exitDiffer {
		t.Errorf("exit = %d, want %d", got, exitDiffer)
	}
	if !strings.Contains(out.String(), "Binary files") {
		t.Errorf("output = %q", out.String())
	}
	if got := run([]string{"diff", a, a}, &out, &out); got != exitSame {
		t.Errorf("identical binary exit = %d, want %d", got, exitSame)
	}
}

// TestDiffGolden checks full output. Run "go test ./cmd/gocompare -update"
// after an intentional output change, then review the golden diff.
func TestDiffGolden(t *testing.T) {
	tests := []struct {
		golden string
		args   []string
	}{
		{"unified.golden", []string{"diff", "testdata/left.txt", "testdata/right.txt"}},
		{"unified-U0.golden", []string{"diff", "-U", "0", "testdata/left.txt", "testdata/right.txt"}},
		{"rows.golden.json", []string{"diff", "-json", "testdata/left.txt", "testdata/right.txt"}},
		// The Beyond Compare Isolate example: left "3" (line 4) unpaired from right "5".
		{"isolate.golden.json", []string{"diff", "-json", "-isolate", "left:4", "testdata/left.txt", "testdata/right.txt"}},
		// Align left "theta" (13) with right "theta-and-a-half" (14) instead of "THETA".
		{"align.golden", []string{"diff", "-align", "13:14", "testdata/left.txt", "testdata/right.txt"}},
	}
	for _, tt := range tests {
		t.Run(tt.golden, func(t *testing.T) {
			var out, errOut bytes.Buffer
			run(tt.args, &out, &errOut)
			if errOut.Len() > 0 {
				t.Fatalf("stderr: %s", errOut.String())
			}
			got := stripTimestamps(out.String())
			path := filepath.Join("testdata", tt.golden)
			if *update {
				if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if got != string(want) {
				t.Errorf("output differs from %s:\n%s", path, got)
			}
		})
	}
}

// stripTimestamps removes the mtime from ---/+++ headers, which depends on
// when the repository was checked out.
func stripTimestamps(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		if strings.HasPrefix(l, "--- ") || strings.HasPrefix(l, "+++ ") {
			if tab := strings.IndexByte(l, '\t'); tab >= 0 {
				lines[i] = l[:tab]
			}
		}
	}
	return strings.Join(lines, "\n")
}

// Without a subcommand, arguments are paths for the GUI.
func TestGUIRouting(t *testing.T) {
	var got []string
	called := false
	var gotSession string
	launchGUI = func(paths []string, session string, _ io.Writer) int {
		called, got, gotSession = true, paths, session
		return exitSame
	}
	defer func() { launchGUI = runGUI }()

	for _, tt := range []struct {
		args []string
		want []string
	}{
		{nil, nil},
		{[]string{"a.txt"}, []string{"a.txt"}},
		{[]string{"a.txt", "b.txt"}, []string{"a.txt", "b.txt"}},
		{[]string{"-psn_0_12345", "a.txt"}, []string{"a.txt"}},
	} {
		called, got = false, nil
		var out bytes.Buffer
		if code := run(tt.args, &out, &out); code != exitSame || !called || !reflect.DeepEqual(got, tt.want) {
			t.Errorf("run(%q): code %d, GUI called %v with %q", tt.args, code, called, got)
		}
	}
	// --session opens a saved session, in any of three spellings.
	for _, args := range [][]string{{"--session", "Nightly"}, {"-session", "Nightly"}, {"--session=Nightly"}} {
		called, gotSession = false, ""
		var out bytes.Buffer
		if code := run(args, &out, &out); code != exitSame || !called || gotSession != "Nightly" {
			t.Errorf("run(%q): code %d, session %q", args, code, gotSession)
		}
	}
	for _, args := range [][]string{{"--session"}, {"--session="}, {"--session", "x", "a.txt"}} {
		called = false
		var out bytes.Buffer
		if code := run(args, &out, &out); code != exitError || called {
			t.Errorf("run(%q): code %d, called %v", args, code, called)
		}
	}
}

func TestSessionsCommand(t *testing.T) {
	dir := t.TempDir()
	sessionDir = func() (string, error) { return dir, nil }
	defer func() { sessionDir = settings.DefaultDir }()
	var out bytes.Buffer
	if code := run([]string{"sessions"}, &out, &out); code != exitSame || !strings.Contains(out.String(), "No saved sessions") {
		t.Errorf("empty: %d %q", code, out.String())
	}
	s := session.Open(dir)
	s.Create("text", "/a/x.go", "/b/x.go", "Review", "Work")
	out.Reset()
	if code := run([]string{"sessions"}, &out, &out); code != exitSame || !strings.Contains(out.String(), "Review") || !strings.Contains(out.String(), "/b/x.go") {
		t.Errorf("list: %d %q", code, out.String())
	}
	os.WriteFile(filepath.Join(dir, "sessions.json"), []byte("{bad"), 0o644)
	if code := run([]string{"sessions"}, &out, &out); code != exitError {
		t.Errorf("corrupt file: %d", code)
	}
}

// A binary built without the frontend says how to fix it instead of
// opening an empty window.
func TestGUIWithoutFrontend(t *testing.T) {
	if frontend.Built() {
		t.Skip("frontend/dist is built")
	}
	var out bytes.Buffer
	if code := runGUI(nil, "", &out); code != exitError || !strings.Contains(out.String(), "make gui") {
		t.Errorf("code %d, output %q", code, out.String())
	}
}
