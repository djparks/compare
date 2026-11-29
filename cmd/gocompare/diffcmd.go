package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"compare/internal/diff"
	"compare/internal/report"
	"compare/internal/textio"
)

func runDiff(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("gocompare diff", flag.ContinueOnError)
	fs.SetOutput(stderr)
	context := fs.Int("U", 3, "number of `lines` of unified context")
	asJSON := fs.Bool("json", false, "print aligned rows as JSON instead of a unified diff")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "Usage: gocompare diff [flags] <left> <right>")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return exitSame
		}
		return exitError
	}
	if fs.NArg() != 2 {
		fs.Usage()
		return exitError
	}
	leftPath, rightPath := fs.Arg(0), fs.Arg(1)

	left, err := load(leftPath)
	if err != nil {
		fmt.Fprintf(stderr, "gocompare: %v\n", err)
		return exitError
	}
	right, err := load(rightPath)
	if err != nil {
		fmt.Fprintf(stderr, "gocompare: %v\n", err)
		return exitError
	}

	if left.Binary || right.Binary {
		return diffBinary(left, right, *asJSON, stdout, stderr)
	}

	ops := diff.Lines(compareKeys(left), compareKeys(right))
	code := exitSame
	if !diff.Identical(ops) {
		code = exitDiffer
	}

	if *asJSON {
		out := jsonResult{
			Left:      jsonSide{Path: leftPath},
			Right:     jsonSide{Path: rightPath},
			Identical: code == exitSame,
			Rows:      diff.Align(ops, left.Lines, right.Lines),
		}
		if err := writeJSON(stdout, out); err != nil {
			fmt.Fprintf(stderr, "gocompare: %v\n", err)
			return exitError
		}
		return code
	}

	a := report.Side{Name: leftPath, ModTime: left.ModTime, Lines: left.Lines, FinalNewline: left.FinalNewline}
	b := report.Side{Name: rightPath, ModTime: right.ModTime, Lines: right.Lines, FinalNewline: right.FinalNewline}
	if err := report.WriteUnified(stdout, a, b, ops, *context); err != nil {
		fmt.Fprintf(stderr, "gocompare: %v\n", err)
		return exitError
	}
	return code
}

func load(path string) (*textio.File, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		return nil, fmt.Errorf("%s: is a directory (folder compare arrives in Phase 5)", path)
	}
	return textio.Load(path)
}

// compareKeys returns the strings the diff engine compares. A last line
// without a trailing newline gets a distinct key, so "x" and "x\n" differ,
// as they do for diff(1). Phase 1 turns this into configurable options.
func compareKeys(f *textio.File) []string {
	if f.FinalNewline || len(f.Lines) == 0 {
		return f.Lines
	}
	keys := make([]string, len(f.Lines))
	copy(keys, f.Lines)
	keys[len(keys)-1] += "\x00no-newline"
	return keys
}

func diffBinary(left, right *textio.File, asJSON bool, stdout, stderr io.Writer) int {
	same := bytes.Equal(left.Data, right.Data)
	code := exitSame
	if !same {
		code = exitDiffer
	}
	if asJSON {
		out := jsonResult{
			Left:      jsonSide{Path: left.Path, Binary: left.Binary},
			Right:     jsonSide{Path: right.Path, Binary: right.Binary},
			Identical: same,
		}
		if err := writeJSON(stdout, out); err != nil {
			fmt.Fprintf(stderr, "gocompare: %v\n", err)
			return exitError
		}
		return code
	}
	if !same {
		fmt.Fprintf(stdout, "Binary files %s and %s differ\n", left.Path, right.Path)
	}
	return code
}

type jsonSide struct {
	Path   string `json:"path"`
	Binary bool   `json:"binary,omitempty"`
}

type jsonResult struct {
	Left      jsonSide          `json:"left"`
	Right     jsonSide          `json:"right"`
	Identical bool              `json:"identical"`
	Rows      []diff.AlignedRow `json:"rows,omitempty"`
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}
