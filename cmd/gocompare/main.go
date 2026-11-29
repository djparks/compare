// Command gocompare compares files and folders.
//
// Phase 0 provides a headless "diff" subcommand. The GUI and
// "gocompare left right" arrive in Phase 2.
package main

import (
	"fmt"
	"io"
	"os"
)

// version is overridden at build time with -ldflags "-X main.version=...".
var version = "dev"

// Exit codes follow diff(1).
const (
	exitSame   = 0
	exitDiffer = 1
	exitError  = 2
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		usage(stderr)
		return exitError
	}
	switch args[0] {
	case "diff":
		return runDiff(args[1:], stdout, stderr)
	case "version", "--version", "-version":
		fmt.Fprintf(stdout, "gocompare %s\n", version)
		return exitSame
	case "help", "-h", "-help", "--help":
		usage(stdout)
		return exitSame
	}
	fmt.Fprintf(stderr, "gocompare: unknown command %q\n\n", args[0])
	usage(stderr)
	return exitError
}

func usage(w io.Writer) {
	fmt.Fprint(w, `Usage:
  gocompare diff [flags] <left> <right>   compare two files
  gocompare version                       print the version
  gocompare help                          show this help

Run "gocompare diff -h" for diff flags.

Exit status: 0 if inputs are identical, 1 if they differ, 2 on error.
`)
}
