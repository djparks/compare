package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"compare/internal/diff"
	"compare/internal/report"
	"compare/internal/rules"
	"compare/internal/textio"
)

func runDiff(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("gocompare diff", flag.ContinueOnError)
	fs.SetOutput(stderr)
	context := fs.Int("U", 3, "number of `lines` of unified context")
	asJSON := fs.Bool("json", false, "print aligned rows as JSON instead of a unified diff")
	alg := diff.Myers
	intraline := "word"
	fs.Func("intraline", "with -json, highlight changes inside lines by `unit`: word (default), char or none", func(s string) error {
		if s != "none" {
			if _, err := diff.ParseGranularity(s); err != nil {
				return err
			}
		}
		intraline = s
		return nil
	})
	fs.Func("diff-algorithm", "line matching `algorithm`: myers (minimal, like diff) or histogram (like git --histogram; often more readable)", func(s string) error {
		var err error
		alg, err = diff.ParseAlgorithm(s)
		return err
	})

	// Compare options. Short names follow GNU diff where one exists.
	var opts rules.Options
	fs.BoolVar(&opts.IgnoreCase, "i", false, "ignore case differences")
	fs.BoolVar(&opts.IgnoreSpaceChange, "b", false, "ignore changes in the amount of whitespace")
	fs.BoolVar(&opts.IgnoreAllSpace, "w", false, "ignore all whitespace")
	fs.BoolVar(&opts.IgnoreBlankLines, "B", false, "ignore added or removed blank lines")
	fs.BoolVar(&opts.IgnoreTrailingSpace, "Z", false, "ignore whitespace at line end")
	fs.BoolVar(&opts.IgnoreLeadingSpace, "ignore-leading-space", false, "ignore whitespace at line start")
	fs.BoolVar(&opts.IgnoreLineEndings, "ignore-eol", false, "treat LF, CRLF, CR and a missing final newline as equal")
	var loadOpts textio.Options
	fs.Func("encoding", "`name` of the encoding to assume for files that aren't UTF-8 or UTF-16: Windows-1252 (default) or ISO-8859-1", func(s string) error {
		e, err := textio.ParseEncoding(s)
		loadOpts.Fallback = e
		return err
	})

	var cons diff.Constraints
	fs.Func("align", "align left line L with right line R, as `L:R`, or a block of lines with a block, as L1-L2:R1-R2 (1-based; repeatable)", func(s string) error {
		an, err := parseAnchor(s)
		cons.Anchors = append(cons.Anchors, an)
		return err
	})
	fs.Func("isolate", "never pair these lines: `side:N` or side:N-M, side is left or right (1-based; repeatable)", func(s string) error {
		iso, err := parseIsolation(s)
		cons.Isolations = append(cons.Isolations, iso)
		return err
	})
	// Rules (Phase 7). Off by default, so plain "diff" behaves like diff(1).
	fileType := fs.String("type", "", "apply a file type's rules (comments unimportant): `name` of a built-in type such as Go or Python, or auto to pick one by file name")
	var ignore []string
	fs.Func("ignore-regex", "ignore text matching this regular `expression` (repeatable)", func(s string) error {
		ignore = append(ignore, s)
		return nil
	})
	var reps []rules.Replacement
	fs.Func("replace", "treat `OLD=NEW` as equal: OLD on the left matches NEW on the right (plain text; repeatable)", func(s string) error {
		l, r, ok := strings.Cut(s, "=")
		if !ok || l == "" || r == "" {
			return errors.New("want OLD=NEW")
		}
		reps = append(reps, rules.Replacement{Left: l, Right: r})
		return nil
	})
	moves := fs.Bool("moves", false, "with -json, mark blocks of lines that moved")
	indent := fs.Bool("indent-heuristic", false, "place ambiguous added or removed blocks where they read best, as git does (output may differ from diff)")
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

	left, err := load(leftPath, loadOpts)
	if err != nil {
		fmt.Fprintf(stderr, "gocompare: %v\n", err)
		return exitError
	}
	right, err := load(rightPath, loadOpts)
	if err != nil {
		fmt.Fprintf(stderr, "gocompare: %v\n", err)
		return exitError
	}

	if left.Binary || right.Binary {
		return diffBinary(left, right, *asJSON, stdout, stderr)
	}

	rs := rules.RuleSet{Options: opts, Replacements: reps}
	if rs.Ignore, err = rules.CompilePatterns(ignore); err != nil {
		fmt.Fprintf(stderr, "gocompare: %v\n", err)
		return exitError
	}
	if *fileType != "" {
		types := rules.BuiltinTypes()
		var ft *rules.FileType
		if *fileType == "auto" {
			if ft = rules.MatchType(types, leftPath); ft == nil {
				ft = rules.MatchType(types, rightPath)
			}
		} else if ft = rules.FindType(types, *fileType); ft == nil {
			var names []string
			for _, t := range types {
				names = append(names, t.Name)
			}
			fmt.Fprintf(stderr, "gocompare: unknown file type %q (known: %s)\n", *fileType, strings.Join(names, ", "))
			return exitError
		}
		if ft != nil {
			rs.Grammar, rs.CommentsUnimportant = ft.Grammar, ft.CommentsUnimportant
		}
	}
	leftIn, err := rules.BuildInput(left, &rs, rules.Left)
	if err != nil {
		fmt.Fprintf(stderr, "gocompare: %v\n", err)
		return exitError
	}
	rightIn, err := rules.BuildInput(right, &rs, rules.Right)
	if err != nil {
		fmt.Fprintf(stderr, "gocompare: %v\n", err)
		return exitError
	}
	ops, err := diff.Compare(leftIn, rightIn, diff.Options{Algorithm: alg, Constraints: &cons, IndentHeuristic: *indent})
	if err != nil {
		fmt.Fprintf(stderr, "gocompare: %v\n", err)
		return exitError
	}
	// Whether the files match doesn't depend on constraints: isolating an
	// equal line changes the rows, not the answer.
	code := exitSame
	if !rules.SameContent(leftIn, rightIn) {
		code = exitDiffer
	}

	if *asJSON {
		ao := diff.AlignOptions{Constraints: &cons}
		if *moves {
			ao.Moves = diff.DetectMoves(ops, leftIn, rightIn)
		}
		rows := diff.AlignFull(ops, left.Lines, right.Lines, ao)
		if g, err := diff.ParseGranularity(intraline); err == nil {
			diff.AddIntraline(rows, g)
		}
		out := jsonResult{
			Left:      textSide(left),
			Right:     textSide(right),
			Identical: code == exitSame,
			Rows:      rows,
			Hunks:     diff.Hunks(rows),
		}
		if err := writeJSON(stdout, out); err != nil {
			fmt.Fprintf(stderr, "gocompare: %v\n", err)
			return exitError
		}
		return code
	}

	a := report.Side{Name: leftPath, ModTime: left.ModTime, Lines: left.Lines, EOLs: left.EOLs}
	b := report.Side{Name: rightPath, ModTime: right.ModTime, Lines: right.Lines, EOLs: right.EOLs}
	if err := report.WriteUnified(stdout, a, b, ops, *context); err != nil {
		fmt.Fprintf(stderr, "gocompare: %v\n", err)
		return exitError
	}
	return code
}

// parseLines parses "N" or "N-M" (1-based, inclusive) into a 0-based
// half-open range.
func parseLines(s string) (start, end int, err error) {
	from, to, isRange := strings.Cut(s, "-")
	if !isRange {
		to = from
	}
	n, err1 := strconv.Atoi(from)
	m, err2 := strconv.Atoi(to)
	if err1 != nil || err2 != nil || n < 1 || m < n {
		return 0, 0, fmt.Errorf("want a line N or range N-M with 1 <= N <= M, got %q", s)
	}
	return n - 1, m, nil
}

// parseAnchor parses "L:R" (1-based line numbers), or "L1-L2:R1-R2" to
// align a block of lines with a block.
func parseAnchor(s string) (diff.Anchor, error) {
	l, r, ok := strings.Cut(s, ":")
	if !ok {
		return diff.Anchor{}, fmt.Errorf("want L:R or L1-L2:R1-R2, got %q", s)
	}
	ls, le, err := parseLines(l)
	if err != nil {
		return diff.Anchor{}, err
	}
	rs, re, err := parseLines(r)
	if err != nil {
		return diff.Anchor{}, err
	}
	return diff.Anchor{Left: ls, LeftEnd: le, Right: rs, RightEnd: re}, nil
}

// parseIsolation parses "left:N", "right:N" or "side:N-M" (1-based, inclusive).
func parseIsolation(s string) (diff.Isolation, error) {
	sideName, rng, ok := strings.Cut(s, ":")
	var iso diff.Isolation
	switch sideName {
	case "left":
		iso.Side = diff.Left
	case "right":
		iso.Side = diff.Right
	default:
		ok = false
	}
	if !ok {
		return iso, fmt.Errorf("want left:N or right:N[-M], got %q", s)
	}
	start, end, err := parseLines(rng)
	if err != nil {
		return iso, err
	}
	iso.Start, iso.End = start, end
	return iso, nil
}

func load(path string, opts textio.Options) (*textio.File, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		return nil, fmt.Errorf("%s: is a directory (folder compare arrives in Phase 5)", path)
	}
	return textio.LoadWith(path, opts)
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
	Path       string `json:"path"`
	Binary     bool   `json:"binary,omitempty"`
	Encoding   string `json:"encoding,omitempty"`
	BOM        bool   `json:"bom,omitempty"`
	LineEnding string `json:"lineEnding,omitempty"`
	Mixed      bool   `json:"mixedLineEndings,omitempty"`
}

func textSide(f *textio.File) jsonSide {
	eol, mixed := f.LineEnding()
	return jsonSide{Path: f.Path, Encoding: f.Encoding.String(), BOM: f.BOM, LineEnding: eol.String(), Mixed: mixed}
}

type jsonResult struct {
	Left      jsonSide          `json:"left"`
	Right     jsonSide          `json:"right"`
	Identical bool              `json:"identical"`
	Rows      []diff.AlignedRow `json:"rows,omitempty"`
	Hunks     []diff.Hunk       `json:"hunks,omitempty"`
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}
