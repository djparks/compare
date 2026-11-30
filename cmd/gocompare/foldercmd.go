package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"

	"compare/internal/fsx"
)

// runFolders compares two folders on the command line: "gocompare folders".
func runFolders(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("gocompare folders", flag.ContinueOnError)
	fs.SetOutput(stderr)
	o := fsx.DefaultOptions()
	excludeSet := false
	fs.Func("method", "compare files by `method`: quick (size and time; default), content (bytes) or rules (text options; not available here, same as content)", func(s string) error {
		switch fsx.Method(s) {
		case fsx.Quick, fsx.Content, fsx.Rules:
			o.Method = fsx.Method(s)
			return nil
		}
		return fmt.Errorf("unknown method %q", s)
	})
	fs.IntVar(&o.TimeTolerance, "tolerance", o.TimeTolerance, "`seconds` two modification times may differ and still be equal")
	fs.BoolVar(&o.IgnoreHourOffsets, "ignore-hours", false, "treat times a whole number of hours apart as equal")
	fs.Func("include", "only compare files matching these `patterns` (comma-separated, repeatable)", func(s string) error {
		o.Include = append(o.Include, fsx.SplitPatterns(s)...)
		return nil
	})
	fs.Func("exclude", "hide files and folders matching these `patterns` (comma-separated, repeatable; replaces the default .git,.DS_Store)", func(s string) error {
		if !excludeSet {
			o.Exclude, excludeSet = nil, true
		}
		o.Exclude = append(o.Exclude, fsx.SplitPatterns(s)...)
		return nil
	})
	fs.BoolVar(&o.GitIgnore, "gitignore", false, "also hide what .gitignore files ignore")
	fs.Func("symlinks", "symbolic links: follow (default), target (compare link targets) or skip", func(s string) error {
		switch fsx.Symlinks(s) {
		case fsx.Follow, fsx.LinkTarget, fsx.SkipLinks:
			o.Symlinks = fsx.Symlinks(s)
			return nil
		}
		return fmt.Errorf("unknown symlinks choice %q", s)
	})
	fs.StringVar(&o.CaseNames, "case", "auto", "match names ignoring case: auto, on or off")
	fs.BoolVar(&o.Flatten, "flatten", false, "ignore folder structure; pair files by name")
	all := fs.Bool("all", false, "also list files that are the same")
	syncMode := fs.String("sync", "", "print what a sync in this `mode` would do (update-right, update-left, update-both, mirror-right, mirror-left), without changing anything")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "Usage: gocompare folders [flags] <left> <right>\n\nEither side may be an archive (zip, jar, tar, tar.gz, tar.bz2), compared as a folder.")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return exitError
	}
	if fs.NArg() != 2 {
		fs.Usage()
		return exitError
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	// Archives (zip, tar, tar.gz, tar.bz2) are compared as folders.
	roots := [2]string{fs.Arg(0), fs.Arg(1)}
	for i, p := range roots {
		if fi, err := os.Stat(p); err == nil && !fi.IsDir() && fsx.IsArchive(p) {
			dir, err := os.MkdirTemp("", "gocompare-archive-")
			if err != nil {
				fmt.Fprintf(stderr, "gocompare: %v\n", err)
				return exitError
			}
			defer os.RemoveAll(dir)
			if err := fsx.ExtractArchive(ctx, p, dir); err != nil {
				fmt.Fprintf(stderr, "gocompare: %s: %v\n", p, err)
				return exitError
			}
			roots[i] = dir
		}
	}
	res, err := fsx.Compare(ctx, roots[0], roots[1], o, nil)
	if err != nil {
		fmt.Fprintf(stderr, "gocompare: %v\n", err)
		return exitError
	}
	if *syncMode != "" {
		mode, err := fsx.ParseSyncMode(*syncMode)
		if err != nil {
			fmt.Fprintf(stderr, "gocompare: %v\n", err)
			return exitError
		}
		plan := res.PlanSync(mode, fsx.SyncOptions{})
		fsx.Sort(plan.Actions)
		for _, a := range plan.Actions {
			fmt.Fprintf(stdout, "%-6s %-5s %s  (%s)\n", a.Kind, a.Side, a.Rel, a.Reason)
		}
		for _, s := range plan.Skipped {
			fmt.Fprintf(stdout, "skip   %s  (%s)\n", s.Path, s.Reason)
		}
	} else {
		printTree(stdout, res.Root, *all)
	}
	if res.Root.Status == fsx.Same || res.Root.Status == fsx.Unimportant {
		return exitSame
	}
	return exitDiffer
}

// printTree lists files (and one-sided folders) with their status.
func printTree(w io.Writer, e *fsx.Entry, all bool) {
	for _, c := range e.Children {
		p := c.Key
		if c.Left != nil {
			p = c.Left.Path
		} else if c.Right != nil {
			p = c.Right.Path
		}
		oneSided := c.Status == fsx.LeftOnly || c.Status == fsx.RightOnly
		if c.Dir() && !oneSided && c.Status != fsx.Error {
			printTree(w, c, all)
			continue
		}
		if c.Dir() {
			p += "/"
		}
		if c.Status == fsx.Same && !all {
			continue
		}
		status := string(c.Status)
		if c.Newer != "" {
			status += ", " + string(c.Newer) + " newer"
		}
		if c.Left != nil && c.Right != nil && c.Left.Path != c.Right.Path {
			p += " <-> " + c.Right.Path
		}
		fmt.Fprintf(w, "%-24s %s\n", status, p)
	}
}
