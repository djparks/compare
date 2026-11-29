// Package textio loads files for comparison.
//
// Phase 0 scope: read the file, sniff for binary content, strip a UTF-8 BOM,
// and split into lines (LF or CRLF). Phase 1 adds encoding detection
// (UTF-16, legacy code pages), per-file line-ending detection and
// round-trip-safe saving.
package textio

import (
	"bytes"
	"os"
	"strings"
	"time"
)

// sniffLen is how many leading bytes are inspected for binary detection.
const sniffLen = 8000

var utf8BOM = []byte{0xEF, 0xBB, 0xBF}

// File is a loaded file.
type File struct {
	Path    string
	ModTime time.Time
	Data    []byte // raw bytes as read from disk

	// Binary is true when the content looks non-textual. Lines is nil then.
	Binary bool

	// Lines holds the text without line terminators.
	Lines []string
	// FinalNewline reports whether the last line ended with a terminator.
	// It is true for an empty file.
	FinalNewline bool
}

// Load reads and parses the file at path.
func Load(path string) (*File, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	f := &File{Path: path, ModTime: info.ModTime(), Data: data}
	if IsBinary(data) {
		f.Binary = true
		return f, nil
	}
	f.Lines, f.FinalNewline = SplitLines(string(bytes.TrimPrefix(data, utf8BOM)))
	return f, nil
}

// IsBinary uses the same heuristic as git and GNU diff: a NUL byte in the
// first few kilobytes means binary. UTF-16 text contains NULs too; Phase 1
// detects its BOM before calling this.
func IsBinary(data []byte) bool {
	return bytes.IndexByte(data[:min(len(data), sniffLen)], 0) >= 0
}

// SplitLines splits s on "\n", dropping a trailing "\r" from each line.
func SplitLines(s string) (lines []string, finalNewline bool) {
	if s == "" {
		return nil, true
	}
	finalNewline = strings.HasSuffix(s, "\n")
	lines = strings.Split(strings.TrimSuffix(s, "\n"), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSuffix(l, "\r")
	}
	return lines, finalNewline
}
