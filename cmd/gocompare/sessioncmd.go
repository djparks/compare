package main

import (
	"flag"
	"fmt"
	"io"
	"text/tabwriter"

	"compare/internal/session"
	"compare/internal/settings"
)

// sessionDir is where sessions are kept; tests replace it.
var sessionDir = settings.DefaultDir

// runSessions lists the saved (named) sessions: "gocompare sessions".
func runSessions(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("gocompare sessions", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprintln(stderr, "Usage: gocompare sessions\n\nLists saved sessions. Open one with: gocompare --session <name>")
	}
	if err := fs.Parse(args); err != nil || fs.NArg() > 0 {
		if err == nil {
			fs.Usage()
		}
		return exitError
	}
	dir, err := sessionDir()
	if err != nil {
		fmt.Fprintf(stderr, "gocompare: %v\n", err)
		return exitError
	}
	list, err := session.Open(dir).Named()
	if err != nil {
		fmt.Fprintf(stderr, "gocompare: %v\n", err)
		return exitError
	}
	if len(list) == 0 {
		fmt.Fprintln(stdout, "No saved sessions. Save one from a comparison in the app.")
		return exitSame
	}
	w := tabwriter.NewWriter(stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "NAME\tGROUP\tKIND\tLEFT\tRIGHT")
	for _, x := range list {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", x.Name, x.Group, x.Kind, x.Left, x.Right)
	}
	if err := w.Flush(); err != nil {
		return exitError
	}
	return exitSame
}
