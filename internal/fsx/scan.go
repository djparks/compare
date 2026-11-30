// Package fsx compares folder trees and copies, deletes and syncs their
// contents. It has no UI: internal/ui and the CLI drive it.
//
// A comparison scans both trees (concurrently, cancellable), pairs their
// entries folder by folder, compares each file pair with the chosen method
// and rolls the results up into each folder's status. After an operation,
// Rescan refreshes only the entries it touched.
package fsx

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	"compare/internal/rules"
	"compare/internal/textio"
)

// Method is how file pairs are compared.
type Method string

const (
	// Quick compares size and modification time.
	Quick Method = "quick"
	// Content compares the bytes.
	Content Method = "content"
	// Rules compares text with the text compare options, so files that
	// differ only in ignored ways (say, whitespace) are "unimportant".
	// Binary files are compared byte by byte.
	Rules Method = "rules"
)

// Symlinks is how symbolic links are handled.
type Symlinks string

const (
	// Follow compares what links point to. Links that lead back to a
	// folder above them are reported as errors rather than followed.
	Follow Symlinks = "follow"
	// LinkTarget compares the link target strings themselves.
	LinkTarget Symlinks = "target"
	// SkipLinks leaves links out.
	SkipLinks Symlinks = "skip"
)

// Options control a folder comparison.
type Options struct {
	Method Method `json:"method"`
	// TimeTolerance is how many seconds apart two modification times may
	// be and still count as equal (2 suits FAT and exFAT).
	TimeTolerance int `json:"timeTolerance"`
	// IgnoreHourOffsets treats times a whole number of hours apart (up to
	// 24, within the tolerance) as equal: daylight saving and time zone
	// shifts on FAT drives and some network shares.
	IgnoreHourOffsets bool `json:"ignoreHourOffsets"`
	// Include limits files (not folders) to those matching a pattern; empty
	// includes everything. Folders left with nothing to show are hidden.
	Include []string `json:"include"`
	// Exclude hides matching files and folders.
	Exclude []string `json:"exclude"`
	// GitIgnore also hides what each side's .gitignore files ignore. An
	// entry ignored on either side is hidden on both.
	GitIgnore bool     `json:"gitignore"`
	Symlinks  Symlinks `json:"symlinks"`
	// CaseNames is "auto" (match names case-insensitively when either
	// folder is on a case-insensitive file system), "on" or "off". Exact
	// matches are always paired first.
	CaseNames string `json:"caseNames"`
	// Flatten ignores folders: every file is listed once, paired by its
	// path when both sides have it there, otherwise by name.
	Flatten bool `json:"flatten"`
	// Align pairs entries manually (Align With), by relative paths.
	Align []Pair `json:"align"`

	// Text and Fallback configure the Rules method. RuleSet, when set,
	// returns the rules for a file path instead (file types: comments,
	// ignore patterns), and Text is then unused.
	Text     rules.Options                   `json:"-"`
	Fallback textio.Encoding                 `json:"-"`
	RuleSet  func(path string) rules.RuleSet `json:"-"`
	// Workers bounds concurrent directory reads and file compares
	// (default: number of CPUs, at least 4).
	Workers int `json:"-"`
}

// Pair is a manual pairing of a left entry with a right one (Align With),
// by slash-separated paths relative to each root. Both must be in the same
// folder, unless the comparison is flattened.
type Pair struct {
	Left  string `json:"left"`
	Right string `json:"right"`
}

// DefaultOptions returns the options used when none are chosen.
func DefaultOptions() Options {
	return Options{
		Method:        Quick,
		TimeTolerance: 2,
		Include:       []string{},
		Exclude:       []string{".git", ".DS_Store"},
		Align:         []Pair{},
		Symlinks:      Follow,
		CaseNames:     "auto",
	}
}

// Normalize replaces invalid values with defaults.
func (o *Options) Normalize() {
	d := DefaultOptions()
	if !slices.Contains([]Method{Quick, Content, Rules}, o.Method) {
		o.Method = d.Method
	}
	if o.TimeTolerance < 0 || o.TimeTolerance > 24*3600 {
		o.TimeTolerance = d.TimeTolerance
	}
	if !slices.Contains([]Symlinks{Follow, LinkTarget, SkipLinks}, o.Symlinks) {
		o.Symlinks = d.Symlinks
	}
	if !slices.Contains([]string{"auto", "on", "off"}, o.CaseNames) {
		o.CaseNames = d.CaseNames
	}
	if o.Include == nil {
		o.Include = []string{}
	}
	if o.Exclude == nil {
		o.Exclude = []string{}
	}
	if o.Align == nil {
		o.Align = []Pair{}
	}
}

func (o Options) workers() int {
	if o.Workers > 0 {
		return o.Workers
	}
	return max(4, runtime.NumCPU())
}

// Kind is the type of a file system entry.
type Kind uint8

const (
	FileKind Kind = iota
	DirKind
	LinkKind // a link compared by target (Symlinks: LinkTarget)
)

// node is one entry of a scanned tree.
type node struct {
	name     string
	rel      string // slash path from the root
	kind     Kind
	size     int64
	mod      time.Time
	mode     fs.FileMode
	target   string // link target (LinkKind)
	children []*node
	err      error
	// ignored marks an entry a .gitignore hides: kept (without children)
	// only so the other side's entry of the same name is hidden too.
	ignored bool
}

// Progress reports how far a scan or compare is.
type Progress struct {
	Phase string `json:"phase"` // "scan" or "compare"
	Done  int    `json:"done"`
	Total int    `json:"total"` // 0 while scanning (unknown)
	Path  string `json:"path"`
}

// scanner walks one side.
type scanner struct {
	ctx      context.Context
	root     string
	opts     Options
	include  Patterns
	exclude  Patterns
	sem      chan struct{}
	count    *atomic.Int64
	progress func(Progress)
}

func newScanner(ctx context.Context, root string, o Options, sem chan struct{}, count *atomic.Int64, progress func(Progress)) *scanner {
	return &scanner{ctx: ctx, root: root, opts: o, include: CompilePatterns(o.Include), exclude: CompilePatterns(o.Exclude), sem: sem, count: count, progress: progress}
}

func (s *scanner) abs(rel string) string {
	if rel == "" {
		return s.root
	}
	return filepath.Join(s.root, filepath.FromSlash(rel))
}

// stat describes the entry at rel, or returns nil if it doesn't exist or is
// filtered out. ancestors are the folders above it (for cycle detection).
func (s *scanner) stat(rel string, ign ignoreStack, ancestors []os.FileInfo) *node {
	p := s.abs(rel)
	li, err := os.Lstat(p)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return &node{name: path.Base(rel), rel: rel, err: err}
	}
	return s.makeNode(rel, li, ign, ancestors)
}

func (s *scanner) makeNode(rel string, li os.FileInfo, ign ignoreStack, ancestors []os.FileInfo) *node {
	n := &node{name: path.Base(rel), rel: rel}
	if rel == "" {
		n.name = filepath.Base(s.root)
	}
	info := li
	if li.Mode()&fs.ModeSymlink != 0 {
		switch s.opts.Symlinks {
		case SkipLinks:
			if rel != "" {
				return nil
			}
		case LinkTarget:
			if rel != "" {
				n.kind = LinkKind
				n.target, n.err = os.Readlink(s.abs(rel))
				n.mod, n.mode = li.ModTime(), li.Mode()
				return s.filter(n, ign)
			}
		}
		fi, err := os.Stat(s.abs(rel))
		if err != nil {
			n.err = brokenLink(err)
			n.mod, n.mode = li.ModTime(), li.Mode()
			return s.filter(n, ign)
		}
		info = fi
	}
	n.mod, n.mode = info.ModTime(), info.Mode()
	switch {
	case info.IsDir():
		n.kind = DirKind
		for _, a := range ancestors {
			if os.SameFile(a, info) {
				n.err = errCycle
				return s.filter(n, ign)
			}
		}
	case info.Mode().IsRegular():
		n.size = info.Size()
	default:
		// Devices, sockets, pipes: listed but never read.
		n.err = errSpecial
	}
	return s.filter(n, ign)
}

var (
	errCycle   = errors.New("link leads back to a folder above it; not followed")
	errSpecial = errors.New("not a regular file")
)

func brokenLink(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return errors.New("broken link")
	}
	return err
}

// filter applies exclude, include and .gitignore rules (never to the root).
func (s *scanner) filter(n *node, ign ignoreStack) *node {
	if n.rel == "" {
		return n
	}
	dir := n.kind == DirKind
	if s.exclude.Match(n.rel, dir) {
		return nil
	}
	if !dir && len(s.include) > 0 && !s.include.Match(n.rel, false) {
		return nil
	}
	if s.opts.GitIgnore && ign.ignored(n.rel, dir) {
		n.ignored = true
		n.children = nil
	}
	return n
}

// walk fills in n's children recursively. Subfolders are read by other
// goroutines while workers are free.
func (s *scanner) walk(n *node, ign ignoreStack, ancestors []os.FileInfo) {
	if n.kind != DirKind || n.err != nil || n.ignored {
		return
	}
	if err := s.ctx.Err(); err != nil {
		n.err = err
		return
	}
	dir := s.abs(n.rel)
	self, err := os.Stat(dir)
	if err != nil {
		n.err = err
		return
	}
	ancestors = append(slices.Clip(ancestors), self)
	if s.opts.GitIgnore {
		ign = ign.push(dir, n.rel)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		n.err = err
		return
	}
	if c := s.count.Add(int64(len(entries))); s.progress != nil {
		s.progress(Progress{Phase: "scan", Done: int(c), Path: n.rel})
	}
	var wg sync.WaitGroup
	for _, e := range entries {
		rel := e.Name()
		if n.rel != "" {
			rel = n.rel + "/" + e.Name()
		}
		info, err := e.Info()
		var c *node
		switch {
		case errors.Is(err, fs.ErrNotExist):
			continue // removed while listing
		case err != nil:
			c = &node{name: e.Name(), rel: rel, err: err}
		default:
			c = s.makeNode(rel, info, ign, ancestors)
		}
		if c == nil {
			continue
		}
		n.children = append(n.children, c)
		if c.kind != DirKind || c.err != nil || c.ignored {
			continue
		}
		select {
		case s.sem <- struct{}{}:
			wg.Add(1)
			go func() {
				defer wg.Done()
				defer func() { <-s.sem }()
				s.walk(c, ign, ancestors)
			}()
		default:
			s.walk(c, ign, ancestors)
		}
	}
	wg.Wait()
	if len(s.include) > 0 {
		// Hide folders the include patterns left empty.
		n.children = slices.DeleteFunc(n.children, func(c *node) bool {
			return c.kind == DirKind && c.err == nil && !c.ignored && len(c.children) == 0
		})
	}
}

// scanPath scans the entry at rel and everything below it, applying the
// .gitignore files of the folders above it. It returns nil if the entry
// doesn't exist (or is filtered out).
func (s *scanner) scanPath(rel string) *node {
	var ign ignoreStack
	var ancestors []os.FileInfo
	segs := []string{}
	if rel != "" {
		segs = strings.Split(rel, "/")
	}
	cur := ""
	for i := 0; i <= len(segs)-1; i++ {
		dir := s.abs(cur)
		if fi, err := os.Stat(dir); err == nil {
			ancestors = append(ancestors, fi)
		}
		if s.opts.GitIgnore {
			ign = ign.push(dir, cur)
			if ign.ignored(path.Join(cur, segs[i]), true) && i < len(segs)-1 {
				return nil
			}
		}
		cur = path.Join(cur, segs[i])
	}
	n := s.stat(rel, ign, ancestors)
	if n == nil {
		return nil
	}
	s.walk(n, ign, ancestors)
	return n
}

// caseInsensitive reports whether the file system holding dir matches names
// case-insensitively, by looking the path up with one name's case flipped.
func caseInsensitive(dir string) bool {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return defaultCaseInsensitive()
	}
	for p := dir; ; {
		parent, base := filepath.Dir(p), filepath.Base(p)
		if flipped := flipCase(base); flipped != base {
			a, err1 := os.Stat(p)
			b, err2 := os.Stat(filepath.Join(parent, flipped))
			if err1 == nil {
				return err2 == nil && os.SameFile(a, b)
			}
			return defaultCaseInsensitive()
		}
		if parent == p {
			return defaultCaseInsensitive()
		}
		p = parent
	}
}

func flipCase(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case unicode.IsUpper(r):
			return unicode.ToLower(r)
		case unicode.IsLower(r):
			return unicode.ToUpper(r)
		}
		return r
	}, s)
}

func defaultCaseInsensitive() bool {
	return runtime.GOOS == "darwin" || runtime.GOOS == "windows"
}
