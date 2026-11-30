// Command gocompare compares files and folders.
//
// With no arguments, or with one or two paths, it opens the desktop app;
// "gocompare diff" compares on the command line.
package main

import (
	"fmt"
	"io"
	"os"
	"strings"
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

// launchGUI opens the desktop app (with paths, or a session by name);
// tests replace it.
var launchGUI = runGUI

func run(args []string, stdout, stderr io.Writer) int {
	args = guiPaths(args)
	if len(args) == 0 {
		return launchGUI(nil, "", stderr)
	}
	if name, rest, ok, err := sessionFlag(args); ok || err != nil {
		if err != nil {
			fmt.Fprintf(stderr, "gocompare: %v\n", err)
			return exitError
		}
		if len(rest) > 0 {
			fmt.Fprintln(stderr, "gocompare: --session opens a saved session; don't give paths too")
			return exitError
		}
		return launchGUI(nil, name, stderr)
	}
	switch args[0] {
	case "diff":
		return runDiff(args[1:], stdout, stderr)
	case "sessions":
		return runSessions(args[1:], stdout, stderr)
	case "folders":
		return runFolders(args[1:], stdout, stderr)
	case "version", "--version", "-version":
		fmt.Fprintf(stdout, "gocompare %s\n", version)
		return exitSame
	case "help", "-h", "-help", "--help":
		usage(stdout)
		return exitSame
	}
	if strings.HasPrefix(args[0], "-") {
		fmt.Fprintf(stderr, "gocompare: unknown flag %q\n\n", args[0])
		usage(stderr)
		return exitError
	}
	return launchGUI(args, "", stderr)
}

// sessionFlag finds "--session NAME" (also -session, --session=NAME) at the
// start of args.
func sessionFlag(args []string) (name string, rest []string, ok bool, err error) {
	a := args[0]
	for _, p := range []string{"--session", "-session"} {
		switch {
		case a == p:
			if len(args) < 2 || args[1] == "" {
				return "", nil, false, fmt.Errorf("%s needs a session name", p)
			}
			return args[1], args[2:], true, nil
		case strings.HasPrefix(a, p+"="):
			if name = strings.TrimPrefix(a, p+"="); name == "" {
				return "", nil, false, fmt.Errorf("%s needs a session name", p)
			}
			return name, args[1:], true, nil
		}
	}
	return "", nil, false, nil
}

// guiPaths drops the argument macOS may add when an app is launched from the
// Finder (-psn_0_12345).
func guiPaths(args []string) []string {
	var paths []string
	for _, a := range args {
		if !strings.HasPrefix(a, "-psn_") {
			paths = append(paths, a)
		}
	}
	return paths
}

func usage(w io.Writer) {
	fmt.Fprint(w, `Usage:
  gocompare                               open the app
  gocompare <left> [<right>]              open the app comparing two files or folders
  gocompare --session <name>              open the app with a saved session
  gocompare sessions                      list saved sessions
  gocompare diff [flags] <left> <right>   compare two files on the command line
  gocompare folders [flags] <left> <right>
                                          compare two folders on the command line
  gocompare version                       print the version
  gocompare help                          show this help

Run "gocompare diff -h" or "gocompare folders -h" for their flags.

For "gocompare diff" and "gocompare folders", the exit status is 0 if the
inputs are identical, 1 if they differ, and 2 on error.
`)
}
