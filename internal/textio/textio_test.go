package textio

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestSplitLines(t *testing.T) {
	tests := []struct {
		in    string
		lines []string
		final bool
	}{
		{"", nil, true},
		{"a", []string{"a"}, false},
		{"a\n", []string{"a"}, true},
		{"a\r\nb\r\n", []string{"a", "b"}, true},
		{"a\n\n", []string{"a", ""}, true},
		{"\n", []string{""}, true},
	}
	for _, tt := range tests {
		lines, final := SplitLines(tt.in)
		if !reflect.DeepEqual(lines, tt.lines) || final != tt.final {
			t.Errorf("SplitLines(%q) = %q, %v; want %q, %v", tt.in, lines, final, tt.lines, tt.final)
		}
	}
}

func TestLoad(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}

	f, err := Load(write("bom.txt", "\xEF\xBB\xBFhello\nworld\n"))
	if err != nil {
		t.Fatal(err)
	}
	if f.Binary || !reflect.DeepEqual(f.Lines, []string{"hello", "world"}) {
		t.Errorf("bom.txt: binary=%v lines=%q", f.Binary, f.Lines)
	}

	f, err = Load(write("bin.dat", "ab\x00cd"))
	if err != nil {
		t.Fatal(err)
	}
	if !f.Binary || f.Lines != nil {
		t.Errorf("bin.dat: binary=%v lines=%q", f.Binary, f.Lines)
	}

	if _, err := Load(filepath.Join(dir, "missing")); err == nil {
		t.Error("Load(missing) succeeded")
	}
}
