package fsx

import (
	"bufio"
	"bytes"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// Patterns use gitignore-style globs:
//
//   - A pattern without a slash ("*.go", "node_modules") matches an entry's
//     name at any depth.
//   - A pattern with a slash ("docs/*.md", "/build") matches the path
//     relative to the compared folder (or, in a .gitignore, to the folder
//     holding that file). A leading slash only anchors.
//   - "**" as a whole segment matches any number of folders.
//   - A trailing slash ("build/") matches folders only.
//
// "*", "?" and "[...]" work as in path.Match, never crossing a slash.

type pattern struct {
	segs    []string // split at "/"; nil for a name-only pattern
	name    string   // name-only pattern
	dirOnly bool
	negate  bool // gitignore "!pattern"
}

func parsePattern(p string) (pattern, bool) {
	var pt pattern
	if strings.HasPrefix(p, "!") {
		pt.negate = true
		p = p[1:]
	}
	if strings.HasSuffix(p, "/") {
		pt.dirOnly = true
		p = strings.TrimRight(p, "/")
	}
	if p == "" {
		return pt, false
	}
	if !strings.Contains(p, "/") {
		if _, err := path.Match(p, ""); err != nil {
			return pt, false
		}
		pt.name = p
		return pt, true
	}
	p = strings.TrimPrefix(p, "/")
	pt.segs = strings.Split(p, "/")
	for _, s := range pt.segs {
		if _, err := path.Match(s, ""); err != nil {
			return pt, false
		}
	}
	return pt, true
}

// match reports whether rel (slash-separated, relative to the pattern's
// base folder) matches.
func (pt pattern) match(rel string, dir bool) bool {
	if pt.dirOnly && !dir {
		return false
	}
	if pt.segs == nil {
		ok, _ := path.Match(pt.name, path.Base(rel))
		return ok
	}
	return matchSegs(pt.segs, strings.Split(rel, "/"))
}

func matchSegs(pat, p []string) bool {
	for len(pat) > 0 {
		if pat[0] == "**" {
			pat = pat[1:]
			if len(pat) == 0 {
				return true
			}
			for i := 0; i <= len(p); i++ {
				if matchSegs(pat, p[i:]) {
					return true
				}
			}
			return false
		}
		if len(p) == 0 {
			return false
		}
		if ok, _ := path.Match(pat[0], p[0]); !ok {
			return false
		}
		pat, p = pat[1:], p[1:]
	}
	return len(p) == 0
}

// Patterns is a list of user patterns (include or exclude).
type Patterns []pattern

// CompilePatterns parses patterns, skipping blank and invalid ones.
func CompilePatterns(list []string) Patterns {
	var out Patterns
	for _, s := range list {
		s = strings.TrimSpace(s)
		if pt, ok := parsePattern(s); ok && !pt.negate {
			out = append(out, pt)
		}
	}
	return out
}

// Match reports whether any pattern matches rel.
func (ps Patterns) Match(rel string, dir bool) bool {
	for _, pt := range ps {
		if pt.match(rel, dir) {
			return true
		}
	}
	return false
}

// SplitPatterns splits a user-typed list at commas, semicolons and
// newlines.
func SplitPatterns(s string) []string {
	f := strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ';' || r == '\n' })
	out := f[:0]
	for _, p := range f {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// ignoreFile is one .gitignore: its patterns apply to paths below base.
type ignoreFile struct {
	base string // slash path of its folder, relative to the root ("" = root)
	pats []pattern
}

// ignoreStack holds the .gitignore files from the root down to a folder.
// Later (deeper) files take precedence, and within a file the last
// matching pattern wins, as in git.
type ignoreStack []ignoreFile

func readIgnore(dir, base string) (ignoreFile, bool) {
	data, err := os.ReadFile(filepath.Join(dir, ".gitignore"))
	if err != nil {
		return ignoreFile{}, false
	}
	f := ignoreFile{base: base}
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		line := strings.TrimRight(sc.Text(), " \t\r")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, `\`) // "\#name", "\!name"
		if pt, ok := parsePattern(line); ok {
			f.pats = append(f.pats, pt)
		}
	}
	return f, len(f.pats) > 0
}

// push returns the stack with dir's .gitignore added, if it has one.
func (s ignoreStack) push(dir, rel string) ignoreStack {
	f, ok := readIgnore(dir, rel)
	if !ok {
		return s
	}
	out := make(ignoreStack, len(s), len(s)+1)
	copy(out, s)
	return append(out, f)
}

func (s ignoreStack) ignored(rel string, dir bool) bool {
	for i := len(s) - 1; i >= 0; i-- {
		f := s[i]
		sub := rel
		if f.base != "" {
			if !strings.HasPrefix(rel, f.base+"/") {
				continue
			}
			sub = rel[len(f.base)+1:]
		}
		for j := len(f.pats) - 1; j >= 0; j-- {
			if f.pats[j].match(sub, dir) {
				return !f.pats[j].negate
			}
		}
	}
	return false
}
