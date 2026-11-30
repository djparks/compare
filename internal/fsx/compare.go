package fsx

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"compare/internal/rules"
	"compare/internal/textio"
)

// Status is an entry's comparison result.
type Status string

const (
	Same Status = "same"
	// Unimportant files differ only in ways the text compare options
	// ignore (Rules method); folders hold nothing worse.
	Unimportant Status = "unimportant"
	Different   Status = "different"
	LeftOnly    Status = "left-only"
	RightOnly   Status = "right-only"
	// Error: one side couldn't be read.
	Error Status = "error"
)

// Side names one side of a comparison.
type Side string

const (
	Left  Side = "left"
	Right Side = "right"
)

// Other returns the opposite side.
func (s Side) Other() Side {
	if s == Left {
		return Right
	}
	return Left
}

// Item is one side of an entry.
type Item struct {
	// Path is slash-separated, relative to that side's root.
	Path    string    `json:"path"`
	Name    string    `json:"name"`
	Size    int64     `json:"size"`
	ModTime time.Time `json:"modTime"`
	Mode    uint32    `json:"mode"`
	// Link is the link target, when links are compared by target.
	Link string `json:"link,omitempty"`
	Err  string `json:"err,omitempty"`
}

// Counts are the statuses of the files (not folders) below a folder.
type Counts struct {
	Same        int `json:"same"`
	Unimportant int `json:"unimportant"`
	Different   int `json:"different"`
	LeftOnly    int `json:"leftOnly"`
	RightOnly   int `json:"rightOnly"`
	Errors      int `json:"errors"`
	// LeftNewer and RightNewer count the different files by newer side.
	LeftNewer  int `json:"leftNewer"`
	RightNewer int `json:"rightNewer"`
}

func (c *Counts) add(o Counts) {
	c.Same += o.Same
	c.Unimportant += o.Unimportant
	c.Different += o.Different
	c.LeftOnly += o.LeftOnly
	c.RightOnly += o.RightOnly
	c.Errors += o.Errors
	c.LeftNewer += o.LeftNewer
	c.RightNewer += o.RightNewer
}

// Differences is how many files differ or exist on one side only.
func (c Counts) Differences() int { return c.Different + c.LeftOnly + c.RightOnly + c.Errors }

// Entry is a pair of entries (either may be missing) in the result tree.
type Entry struct {
	// Key identifies the entry within its comparison: its parent's key,
	// "/" and its name (no leading slash for the root's children).
	Key   string `json:"key"`
	Name  string `json:"name"`
	Kind  Kind   `json:"kind"`
	Left  *Item  `json:"left"`
	Right *Item  `json:"right"`
	// Status of the pair; for folders present on both sides, the worst
	// status below.
	Status Status `json:"status"`
	// Newer is the side with the later modification time, for different
	// files.
	Newer Side `json:"newer,omitempty"`
	// Aligned is set when the pair comes from Align With.
	Aligned bool `json:"aligned,omitempty"`
	// Counts (folders) are the statuses of the files below.
	Counts   Counts   `json:"counts"`
	Children []*Entry `json:"-"`

	parent *Entry
	nodes  [2]*node
}

// Dir reports whether the entry is a folder.
func (e *Entry) Dir() bool { return e.Kind == DirKind }

// Item returns the entry's item on one side (nil if missing).
func (e *Entry) Item(s Side) *Item {
	if s == Left {
		return e.Left
	}
	return e.Right
}

// Parent returns the entry's folder (nil for the root).
func (e *Entry) Parent() *Entry { return e.parent }

// Walk calls f for e and everything below it, parents first; f returns
// false to skip an entry's children.
func (e *Entry) Walk(f func(*Entry) bool) {
	if !f(e) {
		return
	}
	for _, c := range e.Children {
		c.Walk(f)
	}
}

// Result is a finished folder comparison.
type Result struct {
	Left, Right string // the roots
	Root        *Entry
	Options     Options
	// CaseInsensitive is set when names were also matched ignoring case.
	CaseInsensitive bool

	mu    sync.Mutex
	byKey map[string]*Entry
	align map[[2]string]bool // pairs from Options.Align
	sides [2]*scanner
}

// Compare scans and compares two folders. progress, if not nil, is called
// (from several goroutines) as the work goes on. Cancelling ctx stops the
// comparison with ctx's error.
func Compare(ctx context.Context, left, right string, o Options, progress func(Progress)) (*Result, error) {
	o.Normalize()
	r := &Result{Left: left, Right: right, Options: o}
	switch o.CaseNames {
	case "on":
		r.CaseInsensitive = true
	case "auto":
		r.CaseInsensitive = caseInsensitive(left) || caseInsensitive(right)
	}
	for _, p := range o.Align {
		r.alignKey(p)
	}
	root, err := r.build(ctx, progress)
	if err != nil {
		return nil, err
	}
	r.Root = root
	r.reindex()
	return r, nil
}

func (r *Result) alignKey(p Pair) {
	if r.align == nil {
		r.align = map[[2]string]bool{}
	}
	r.align[[2]string{p.Left, p.Right}] = true
}

// build scans and compares both trees from the roots.
func (r *Result) build(ctx context.Context, progress func(Progress)) (*Entry, error) {
	sem := make(chan struct{}, r.Options.workers())
	var count atomic.Int64
	var nodes [2]*node
	var wg sync.WaitGroup
	for i, root := range [2]string{r.Left, r.Right} {
		s := newScanner(ctx, root, r.Options, sem, &count, progress)
		r.sides[i] = s
		wg.Add(1)
		go func() {
			defer wg.Done()
			nodes[i] = s.scanPath("")
		}()
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	for i, n := range nodes {
		root := [2]string{r.Left, r.Right}[i]
		switch {
		case n == nil:
			return nil, &os.PathError{Op: "open", Path: root, Err: os.ErrNotExist}
		case n.err != nil:
			return nil, &os.PathError{Op: "read", Path: root, Err: n.err}
		case n.kind != DirKind:
			return nil, errors.New(root + " is not a folder")
		}
	}
	e := &Entry{Kind: DirKind, nodes: nodes, Left: item(nodes[0]), Right: item(nodes[1])}
	if r.Options.Flatten {
		r.pairFlat(e)
	} else {
		r.pairChildren(e)
	}
	if err := r.compareFiles(ctx, e, progress); err != nil {
		return nil, err
	}
	rollup(e)
	return e, nil
}

func item(n *node) *Item {
	if n == nil {
		return nil
	}
	it := &Item{Path: n.rel, Name: n.name, Size: n.size, ModTime: n.mod, Mode: uint32(n.mode), Link: n.target}
	if n.err != nil {
		it.Err = n.err.Error()
	}
	return it
}

// pairOf makes the entry for two nodes (either may be nil). It returns nil
// when the pair is hidden by a .gitignore.
func (r *Result) pairOf(l, rn *node, parentKey string, aligned bool) *Entry {
	if l == nil && rn == nil || (l != nil && l.ignored) || (rn != nil && rn.ignored) {
		return nil
	}
	e := &Entry{nodes: [2]*node{l, rn}, Left: item(l), Right: item(rn), Aligned: aligned}
	n := l
	if n == nil {
		n = rn
	}
	e.Name, e.Kind = n.name, n.kind
	if parentKey == "" {
		e.Key = e.Name
	} else {
		e.Key = parentKey + "/" + e.Name
	}
	return e
}

// pairChildren pairs the children of a folder entry, recursively.
func (r *Result) pairChildren(e *Entry) {
	var ln, rn []*node
	if e.nodes[0] != nil {
		ln = e.nodes[0].children
	}
	if e.nodes[1] != nil {
		rn = e.nodes[1].children
	}
	e.Children = nil
	used := map[string]bool{}
	add := func(l, rr *node, aligned bool) {
		c := r.pairOf(l, rr, e.Key, aligned)
		if c == nil {
			return
		}
		// Keys must be unique: a name can appear twice (a file and a folder
		// of the same name, or an aligned pair hiding a namesake).
		base := c.Key
		for i := 2; used[c.Key]; i++ {
			c.Key = base + "~" + strconv.Itoa(i)
		}
		used[c.Key] = true
		c.parent = e
		e.Children = append(e.Children, c)
		if c.Dir() {
			r.pairChildren(c)
		}
	}
	lUsed := make([]bool, len(ln))
	rUsed := make([]bool, len(rn))
	// 1. Align With pairs.
	if len(r.align) > 0 {
		for i, a := range ln {
			for j, b := range rn {
				if !rUsed[j] && r.align[[2]string{a.rel, b.rel}] && sameKind(a, b) {
					lUsed[i], rUsed[j] = true, true
					add(a, b, true)
					break
				}
			}
		}
	}
	// 2. Exact names; 3. names ignoring case.
	match := func(key func(string) string) {
		idx := map[string][]int{}
		for j, b := range rn {
			if !rUsed[j] {
				k := key(b.name)
				idx[k] = append(idx[k], j)
			}
		}
		for i, a := range ln {
			if lUsed[i] {
				continue
			}
			for _, j := range idx[key(a.name)] {
				if !rUsed[j] && sameKind(a, rn[j]) {
					lUsed[i], rUsed[j] = true, true
					add(a, rn[j], false)
					break
				}
			}
		}
	}
	match(func(s string) string { return s })
	if r.CaseInsensitive {
		match(strings.ToLower)
	}
	for i, a := range ln {
		if !lUsed[i] {
			add(a, nil, false)
		}
	}
	for j, b := range rn {
		if !rUsed[j] {
			add(nil, b, false)
		}
	}
	sortEntries(e.Children)
}

func sameKind(a, b *node) bool { return a.kind == b.kind }

// sortEntries puts folders first, then sorts by name ignoring case.
func sortEntries(list []*Entry) {
	slices.SortStableFunc(list, func(a, b *Entry) int {
		if a.Dir() != b.Dir() {
			if a.Dir() {
				return -1
			}
			return 1
		}
		if c := strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); c != 0 {
			return c
		}
		return strings.Compare(a.Key, b.Key)
	})
}

// pairFlat lists every file of both trees directly under the root, paired
// by relative path where both sides have it, otherwise by name.
func (r *Result) pairFlat(root *Entry) {
	files := func(n *node) []*node {
		var out []*node
		var rec func(*node)
		rec = func(n *node) {
			for _, c := range n.children {
				if c.ignored {
					continue
				}
				if c.kind == DirKind && c.err == nil {
					rec(c)
				} else {
					out = append(out, c)
				}
			}
		}
		if n != nil {
			rec(n)
		}
		slices.SortFunc(out, func(a, b *node) int { return strings.Compare(a.rel, b.rel) })
		return out
	}
	ln, rn := files(root.nodes[0]), files(root.nodes[1])
	lUsed := make([]bool, len(ln))
	rUsed := make([]bool, len(rn))
	root.Children = nil
	add := func(a, b *node, aligned bool) {
		c := r.pairOf(a, b, "", aligned)
		if a != nil {
			c.Key = a.rel
		} else {
			c.Key = "\x00" + b.rel // can't collide with a left path
		}
		c.parent = root
		root.Children = append(root.Children, c)
	}
	match := func(key func(*node) string) {
		idx := map[string][]int{}
		for j, b := range rn {
			if !rUsed[j] {
				idx[key(b)] = append(idx[key(b)], j)
			}
		}
		for i, a := range ln {
			if lUsed[i] {
				continue
			}
			for _, j := range idx[key(a)] {
				if !rUsed[j] && sameKind(a, rn[j]) {
					lUsed[i], rUsed[j] = true, true
					add(a, rn[j], false)
					break
				}
			}
		}
	}
	if len(r.align) > 0 {
		for i, a := range ln {
			for j, b := range rn {
				if !rUsed[j] && r.align[[2]string{a.rel, b.rel}] && sameKind(a, b) {
					lUsed[i], rUsed[j] = true, true
					add(a, b, true)
					break
				}
			}
		}
	}
	match(func(n *node) string { return n.rel })
	if r.CaseInsensitive {
		match(func(n *node) string { return strings.ToLower(n.rel) })
	}
	match(func(n *node) string { return n.name })
	if r.CaseInsensitive {
		match(func(n *node) string { return strings.ToLower(n.name) })
	}
	for i, a := range ln {
		if !lUsed[i] {
			add(a, nil, false)
		}
	}
	for j, b := range rn {
		if !rUsed[j] {
			add(nil, b, false)
		}
	}
	slices.SortStableFunc(root.Children, func(a, b *Entry) int {
		pa, pb := a.Left, b.Left
		if pa == nil {
			pa = a.Right
		}
		if pb == nil {
			pb = b.Right
		}
		if c := strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); c != 0 {
			return c
		}
		return strings.Compare(pa.Path, pb.Path)
	})
}

// compareFiles sets the status of every file pair below e, comparing
// contents with a pool of workers where the method needs it.
func (r *Result) compareFiles(ctx context.Context, e *Entry, progress func(Progress)) error {
	var work []*Entry
	e.Walk(func(c *Entry) bool {
		if c.Dir() && c.Left != nil && c.Right != nil && c.Left.Err == "" && c.Right.Err == "" {
			return true
		}
		if !r.classify(c) {
			work = append(work, c)
		}
		return c.Dir()
	})
	if len(work) == 0 {
		return nil
	}
	var done atomic.Int64
	jobs := make(chan *Entry)
	var wg sync.WaitGroup
	for range min(r.Options.workers(), len(work)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for c := range jobs {
				r.compareContent(ctx, c)
				n := done.Add(1)
				if progress != nil {
					progress(Progress{Phase: "compare", Done: int(n), Total: len(work), Path: c.Left.Path})
				}
			}
		}()
	}
feed:
	for _, c := range work {
		select {
		case jobs <- c:
		case <-ctx.Done():
			break feed
		}
	}
	close(jobs)
	wg.Wait()
	return ctx.Err()
}

// classify sets the status of anything that needs no file reads, and
// reports false for file pairs whose contents must be compared.
func (r *Result) classify(c *Entry) bool {
	l, rt := c.Left, c.Right
	switch {
	case l != nil && l.Err != "", rt != nil && rt.Err != "":
		c.Status = Error
		return true
	case rt == nil:
		c.Status = LeftOnly
		return true
	case l == nil:
		c.Status = RightOnly
		return true
	case c.Dir():
		return true // rolled up later
	case c.Kind == LinkKind:
		c.Status = Same
		if l.Link != rt.Link {
			c.Status = Different
		}
		return true
	}
	timeSame := r.timesEqual(l.ModTime, rt.ModTime)
	if !timeSame {
		c.Newer = Left
		if rt.ModTime.After(l.ModTime) {
			c.Newer = Right
		}
	}
	switch r.Options.Method {
	case Quick:
		c.Status = Different
		if l.Size == rt.Size && timeSame {
			c.Status, c.Newer = Same, ""
		}
		return true
	case Content:
		if l.Size != rt.Size {
			c.Status = Different
			return true
		}
	}
	return false
}

func (r *Result) timesEqual(a, b time.Time) bool {
	d := a.Sub(b)
	if d < 0 {
		d = -d
	}
	tol := time.Duration(r.Options.TimeTolerance) * time.Second
	if d <= tol {
		return true
	}
	if r.Options.IgnoreHourOffsets {
		for h := time.Hour; h <= 24*time.Hour; h += time.Hour {
			if off := d - h; off <= tol && off >= -tol {
				return true
			}
		}
	}
	return false
}

// maxTextCompare is the largest file the Rules method loads as text;
// bigger files are compared byte by byte.
const maxTextCompare = 64 << 20

func (r *Result) compareContent(ctx context.Context, c *Entry) {
	lp := r.sides[0].abs(c.Left.Path)
	rp := r.sides[1].abs(c.Right.Path)
	if c.Left.Size == c.Right.Size {
		same, err := sameBytes(ctx, lp, rp)
		switch {
		case err != nil:
			c.Status = Error
			c.Left.Err = err.Error()
			return
		case same:
			c.Status, c.Newer = Same, ""
			return
		}
	}
	c.Status = Different
	if r.Options.Method != Rules || c.Left.Size > maxTextCompare || c.Right.Size > maxTextCompare {
		return
	}
	opts := textio.Options{Fallback: r.Options.Fallback}
	lf, err1 := textio.LoadWith(lp, opts)
	rf, err2 := textio.LoadWith(rp, opts)
	if err1 != nil || err2 != nil || lf.Binary || rf.Binary {
		return
	}
	rs := rules.RuleSet{Options: r.Options.Text}
	if r.Options.RuleSet != nil {
		rs = r.Options.RuleSet(lp)
	}
	lin, err1 := rules.BuildInput(lf, &rs, rules.Left)
	rin, err2 := rules.BuildInput(rf, &rs, rules.Right)
	if err1 == nil && err2 == nil && rules.SameContent(lin, rin) {
		c.Status = Unimportant
	}
}

// bufPool holds the buffer pairs sameBytes reads into: one pair per
// worker in use, not two fresh buffers per file pair.
var bufPool = sync.Pool{New: func() any {
	const chunk = 128 << 10
	return &[2][]byte{make([]byte, chunk), make([]byte, chunk)}
}}

// sameBytes compares two files of the same size.
func sameBytes(ctx context.Context, a, b string) (bool, error) {
	fa, err := os.Open(a)
	if err != nil {
		return false, err
	}
	defer fa.Close()
	fb, err := os.Open(b)
	if err != nil {
		return false, err
	}
	defer fb.Close()
	bufs := bufPool.Get().(*[2][]byte)
	defer bufPool.Put(bufs)
	ba, bb := bufs[0], bufs[1]
	for {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		na, ea := io.ReadFull(fa, ba)
		nb, eb := io.ReadFull(fb, bb)
		if na != nb || !bytes.Equal(ba[:na], bb[:nb]) {
			return false, nil
		}
		aEnd := ea == io.EOF || ea == io.ErrUnexpectedEOF
		bEnd := eb == io.EOF || eb == io.ErrUnexpectedEOF
		if ea != nil && !aEnd {
			return false, ea
		}
		if eb != nil && !bEnd {
			return false, eb
		}
		if aEnd || bEnd {
			return aEnd && bEnd, nil
		}
	}
}

// rollup computes folder statuses and counts below e.
func rollup(e *Entry) {
	if !e.Dir() {
		return
	}
	e.Counts = Counts{}
	for _, c := range e.Children {
		if c.Dir() {
			rollup(c)
			e.Counts.add(c.Counts)
			if c.Status == Error && c.Counts.Errors == 0 {
				e.Counts.Errors++
			}
			continue
		}
		switch c.Status {
		case Same:
			e.Counts.Same++
		case Unimportant:
			e.Counts.Unimportant++
		case Different:
			e.Counts.Different++
			switch c.Newer {
			case Left:
				e.Counts.LeftNewer++
			case Right:
				e.Counts.RightNewer++
			}
		case LeftOnly:
			e.Counts.LeftOnly++
		case RightOnly:
			e.Counts.RightOnly++
		case Error:
			e.Counts.Errors++
		}
	}
	switch {
	case e.Left != nil && e.Left.Err != "", e.Right != nil && e.Right.Err != "":
		e.Status = Error
	case e.Right == nil:
		e.Status = LeftOnly
	case e.Left == nil:
		e.Status = RightOnly
	case e.Counts.Differences() > 0 || hasOrphanDir(e):
		e.Status = Different
	case e.Counts.Unimportant > 0:
		e.Status = Unimportant
	default:
		e.Status = Same
	}
}

// hasOrphanDir reports an (empty) folder present on one side only, which
// counts no files but still makes its parent different.
func hasOrphanDir(e *Entry) bool {
	for _, c := range e.Children {
		if c.Dir() && (c.Status != Same && c.Status != Unimportant) {
			return true
		}
	}
	return false
}

// Find returns the entry with the given key ("" is the root), or nil.
func (r *Result) Find(key string) *Entry {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.byKey[key]
}

// Abs returns the absolute path of an entry's item on one side.
func (r *Result) Abs(s Side, rel string) string {
	if s == Left {
		return r.sides[0].abs(rel)
	}
	return r.sides[1].abs(rel)
}

// Root returns that side's root folder.
func (r *Result) RootOf(s Side) string {
	if s == Left {
		return r.Left
	}
	return r.Right
}

// Dest returns where e's item from side "from" goes on the other side:
// the existing item there, or the matching place in the other tree.
func (r *Result) Dest(e *Entry, from Side) string {
	to := from.Other()
	if it := e.Item(to); it != nil {
		return it.Path
	}
	src := e.Item(from)
	switch {
	case r.Options.Flatten:
		return src.Path
	case e.parent == nil || e.parent.parent == nil:
		return src.Name
	}
	return path.Join(r.Dest(e.parent, from), src.Name)
}

// Rescan refreshes the entries with the given keys (and everything below
// them) after files changed, and updates the folders above them. An entry
// that no longer exists on either side is removed; unknown keys are
// ignored. In a flattened comparison, and when a key is the root (""), the
// whole comparison is redone.
func (r *Result) Rescan(ctx context.Context, keys []string, progress func(Progress)) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	keys = topmost(keys)
	for len(keys) > 0 {
		if r.Options.Flatten || slices.Contains(keys, "") {
			root, err := r.build(ctx, progress)
			if err != nil {
				return err
			}
			r.Root = root
			r.reindex()
			return nil
		}
		var again []string
		for _, k := range keys {
			e := r.byKey[k]
			if e == nil || e.parent == nil {
				continue
			}
			repair, err := r.rescanEntry(ctx, e, progress)
			if err != nil {
				return err
			}
			if repair {
				again = append(again, e.parent.Key)
			}
		}
		rollup(r.Root)
		r.reindex()
		keys = topmost(again)
	}
	return nil
}

func (r *Result) reindex() {
	r.byKey = map[string]*Entry{}
	r.Root.Walk(func(e *Entry) bool {
		r.byKey[e.Key] = e
		return true
	})
}

// topmost drops keys below another key in the list.
func topmost(keys []string) []string {
	slices.Sort(keys)
	keys = slices.Compact(keys)
	var out []string
	for _, k := range keys {
		if len(out) > 0 {
			last := out[len(out)-1]
			if last == "" || strings.HasPrefix(k, last+"/") {
				continue
			}
		}
		out = append(out, k)
	}
	return out
}

// rescanEntry re-reads one entry. It reports true when the entry can't be
// redone on its own (a file became a folder on one side), so its parent
// should be rescanned instead.
func (r *Result) rescanEntry(ctx context.Context, e *Entry, progress func(Progress)) (bool, error) {
	parent := e.parent
	// Where each side's item is, or would be.
	var rels [2]string
	for i, s := range [2]Side{Left, Right} {
		if it := e.Item(s); it != nil {
			rels[i] = it.Path
		} else {
			rels[i] = r.Dest(e, s.Other())
		}
	}
	var nodes [2]*node
	var wg sync.WaitGroup
	var count atomic.Int64
	sem := make(chan struct{}, r.Options.workers())
	for i := range nodes {
		s := *r.sides[i]
		s.ctx, s.progress, s.count, s.sem = ctx, progress, &count, sem
		wg.Add(1)
		go func() {
			defer wg.Done()
			nodes[i] = s.scanPath(rels[i])
		}()
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if nodes[0] != nil && nodes[1] != nil && !sameKind(nodes[0], nodes[1]) {
		return true, nil
	}
	ne := r.pairOf(nodes[0], nodes[1], "", e.Aligned)
	idx := slices.Index(parent.Children, e)
	if ne == nil {
		parent.Children = slices.Delete(parent.Children, idx, idx+1)
	} else {
		ne.Key = e.Key
		ne.parent = parent
		if ne.Dir() {
			r.pairChildren(ne)
		}
		if err := r.compareFiles(ctx, ne, progress); err != nil {
			return false, err
		}
		parent.Children[idx] = ne
	}
	// Folders above may have been created on the other side by a copy.
	for p := parent; p != nil && p.parent != nil; p = p.parent {
		for i, s := range [2]Side{Left, Right} {
			if p.Item(s) != nil {
				continue
			}
			rel := r.Dest(p, s.Other())
			if fi, err := os.Stat(r.sides[i].abs(rel)); err == nil && fi.IsDir() {
				n := &node{name: path.Base(rel), rel: rel, kind: DirKind, mod: fi.ModTime(), mode: fi.Mode()}
				p.nodes[i] = n
				if s == Left {
					p.Left = item(n)
				} else {
					p.Right = item(n)
				}
			}
		}
	}
	return false, nil
}

// Add brings a new item (just created or renamed on one side, in the
// folder with key parentKey) into the comparison: it is paired with an
// unpaired namesake on the other side, or added on its own.
func (r *Result) Add(ctx context.Context, parentKey string, side Side, name string, progress func(Progress)) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	parent := r.byKey[parentKey]
	if parent == nil || !parent.Dir() || parent.Item(side) == nil {
		return errors.New("that folder isn't in the comparison any more; rescan")
	}
	if r.Options.Flatten {
		root, err := r.build(ctx, progress)
		if err != nil {
			return err
		}
		r.Root = root
		r.reindex()
		return nil
	}
	i := 0
	if side == Right {
		i = 1
	}
	s := *r.sides[i]
	var count atomic.Int64
	s.ctx, s.progress, s.count, s.sem = ctx, progress, &count, make(chan struct{}, r.Options.workers())
	n := s.scanPath(path.Join(parent.Item(side).Path, name))
	if err := ctx.Err(); err != nil {
		return err
	}
	if n == nil {
		return nil // filtered out, or gone again
	}
	// An unpaired entry on the other side with this name (or, ignoring
	// case, a similar one) becomes its partner.
	var partner *Entry
	for _, c := range parent.Children {
		other := c.Item(side.Other())
		if c.Item(side) != nil || other == nil || c.Kind != n.kind {
			continue
		}
		if other.Name == name {
			partner = c
			break
		}
		if r.CaseInsensitive && strings.EqualFold(other.Name, name) && partner == nil {
			partner = c
		}
	}
	nodes := [2]*node{}
	nodes[i] = n
	key := ""
	if partner != nil {
		nodes[1-i] = partner.nodes[1-i]
		if nodes[1-i] == nil {
			nodes[1-i] = r.sides[1-i].scanPath(partner.Item(side.Other()).Path)
		}
		key = partner.Key
	}
	e := r.pairOf(nodes[0], nodes[1], parent.Key, false)
	if e == nil {
		return nil
	}
	if key != "" {
		e.Key = key
	} else {
		used := map[string]bool{}
		for _, c := range parent.Children {
			used[c.Key] = true
		}
		base := e.Key
		for j := 2; used[e.Key]; j++ {
			e.Key = base + "~" + strconv.Itoa(j)
		}
	}
	e.parent = parent
	if e.Dir() {
		r.pairChildren(e)
	}
	if err := r.compareFiles(ctx, e, progress); err != nil {
		return err
	}
	if partner != nil {
		parent.Children[slices.Index(parent.Children, partner)] = e
	} else {
		parent.Children = append(parent.Children, e)
		sortEntries(parent.Children)
	}
	rollup(r.Root)
	r.reindex()
	return nil
}

// SetAlign replaces the Align With pairs. Rescan the folders they're in
// (or everything) to apply them.
func (r *Result) SetAlign(pairs []Pair) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.Options.Align = slices.Clone(pairs)
	r.align = nil
	for _, p := range pairs {
		r.alignKey(p)
	}
}
