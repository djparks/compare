package main

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
		{"no args", nil, exitError},
		{"unknown command", []string{"frobnicate"}, exitError},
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
