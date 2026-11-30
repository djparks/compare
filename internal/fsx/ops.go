package fsx

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// ActionKind is what an Action does.
type ActionKind string

const (
	CopyAction   ActionKind = "copy"
	DeleteAction ActionKind = "delete" // a file, or a folder and everything in it
	MkdirAction  ActionKind = "mkdir"
	// RmdirAction removes a folder only if it is empty (after the deletes
	// before it); a folder still holding hidden or excluded items stays.
	RmdirAction ActionKind = "rmdir"
)

// Action is one planned file operation.
type Action struct {
	Kind ActionKind `json:"kind"`
	// Key is the entry to rescan afterwards ("" for the root).
	Key string `json:"key"`
	// Side is the side written to: the copy's target, or where something
	// is deleted. Empty for a copy outside the comparison.
	Side Side `json:"side"`
	// Src is the file copied (absolute); Dst the path written or deleted.
	Src string `json:"src,omitempty"`
	Dst string `json:"dst"`
	// Rel is Dst relative to its root, for display.
	Rel  string `json:"rel"`
	Dir  bool   `json:"dir"`
	Size int64  `json:"size"`
	// Overwrite is set when Dst already existed when the plan was made.
	Overwrite bool `json:"overwrite"`
	// Link, when set, makes the copy a symbolic link with this target.
	Link   string `json:"link,omitempty"`
	Reason string `json:"reason,omitempty"`
}

// ApplyOptions control how actions are carried out.
type ApplyOptions struct {
	// Trash moves deleted items to the system trash instead of deleting
	// them permanently.
	Trash         bool `json:"trash"`
	PreserveTimes bool `json:"preserveTimes"`
	PreservePerms bool `json:"preservePerms"`
}

// Outcome is what happened to one action.
type Outcome struct {
	Action Action `json:"action"`
	Err    string `json:"err,omitempty"`
	// Note explains an action that was skipped without an error.
	Note string `json:"note,omitempty"`
}

// Summary totals a run's outcomes.
type Summary struct {
	Copied  int   `json:"copied"`
	Bytes   int64 `json:"bytes"`
	Deleted int   `json:"deleted"`
	Created int   `json:"created"`
	Skipped int   `json:"skipped"`
	Errors  int   `json:"errors"`
}

// Summarize totals outcomes.
func Summarize(out []Outcome) Summary {
	var s Summary
	for _, o := range out {
		switch {
		case o.Err != "":
			s.Errors++
		case o.Note != "":
			s.Skipped++
		case o.Action.Kind == CopyAction:
			s.Copied++
			s.Bytes += o.Action.Size
		case o.Action.Kind == DeleteAction, o.Action.Kind == RmdirAction:
			s.Deleted++
		case o.Action.Kind == MkdirAction:
			s.Created++
		}
	}
	return s
}

// order is the sequence actions run in: deletes first (so a file can
// replace a folder of the same name), then folders are created and files
// copied.
func order(k ActionKind) int {
	switch k {
	case DeleteAction:
		return 0
	case RmdirAction:
		return 1
	case MkdirAction:
		return 2
	}
	return 3
}

// Sort puts actions in the order Apply runs them. Folder removals go
// deepest first; everything else keeps its order.
func Sort(actions []Action) {
	slices.SortStableFunc(actions, func(a, b Action) int {
		if c := order(a.Kind) - order(b.Kind); c != 0 {
			return c
		}
		if a.Kind == RmdirAction {
			return strings.Count(b.Dst, string(filepath.Separator)) - strings.Count(a.Dst, string(filepath.Separator))
		}
		return 0
	})
}

// Apply carries out actions in order (see Sort), continuing after errors.
// It stops early if ctx is cancelled; actions not reached are reported
// with ctx's error.
func Apply(ctx context.Context, actions []Action, o ApplyOptions, progress func(Progress)) []Outcome {
	actions = slices.Clone(actions)
	Sort(actions)
	out := make([]Outcome, 0, len(actions))
	for i, a := range actions {
		if progress != nil {
			progress(Progress{Phase: "apply", Done: i, Total: len(actions), Path: a.Rel})
		}
		if err := ctx.Err(); err != nil {
			out = append(out, Outcome{Action: a, Err: "cancelled"})
			continue
		}
		res := Outcome{Action: a}
		var err error
		switch a.Kind {
		case CopyAction:
			err = copyOne(ctx, a, o)
		case DeleteAction:
			err = remove(a.Dst, o.Trash)
		case MkdirAction:
			err = os.MkdirAll(a.Dst, 0o755)
		case RmdirAction:
			res.Note, err = removeEmptyDir(a.Dst, o.Trash)
		default:
			err = fmt.Errorf("unknown action %q", a.Kind)
		}
		if err != nil {
			res.Err = err.Error()
		}
		out = append(out, res)
	}
	if progress != nil {
		progress(Progress{Phase: "apply", Done: len(actions), Total: len(actions)})
	}
	return out
}

func copyOne(ctx context.Context, a Action, o ApplyOptions) error {
	if !a.Overwrite {
		if _, err := os.Lstat(a.Dst); err == nil {
			return errors.New("the target appeared after the plan was made; not overwritten")
		}
	}
	if err := os.MkdirAll(filepath.Dir(a.Dst), 0o755); err != nil {
		return err
	}
	if a.Link != "" {
		if err := os.Remove(a.Dst); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return os.Symlink(a.Link, a.Dst)
	}
	return CopyFile(ctx, a.Src, a.Dst, o)
}

// CopyFile copies src over dst (creating or replacing it) through a
// temporary file, so dst is never left half-written. If dst is a link, the
// file it points to is replaced.
func CopyFile(ctx context.Context, src, dst string, o ApplyOptions) error {
	si, err := os.Stat(src)
	if err != nil {
		return err
	}
	if !si.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular file", src)
	}
	if real, err := filepath.EvalSymlinks(dst); err == nil {
		dst = real
	}
	perm := fs.FileMode(0o644)
	if di, err := os.Stat(dst); err == nil {
		if di.IsDir() {
			return fmt.Errorf("%s is a folder", dst)
		}
		perm = di.Mode().Perm()
	}
	if o.PreservePerms {
		perm = si.Mode().Perm()
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp, err := os.CreateTemp(filepath.Dir(dst), "."+filepath.Base(dst)+".*.gocompare-tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // no-op after the rename
	if _, err := io.Copy(tmp, ctxReader{ctx, in}); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), perm); err != nil {
		return err
	}
	if o.PreserveTimes {
		if err := os.Chtimes(tmp.Name(), time.Now(), si.ModTime()); err != nil {
			return err
		}
	}
	return os.Rename(tmp.Name(), dst)
}

type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}

func remove(p string, trash bool) error {
	if trash {
		return Trash(p)
	}
	return os.RemoveAll(p)
}

func removeEmptyDir(p string, trash bool) (note string, err error) {
	list, err := os.ReadDir(p)
	if errors.Is(err, fs.ErrNotExist) {
		return "already gone", nil
	}
	if err != nil {
		return "", err
	}
	if len(list) > 0 {
		return "kept: the folder still holds hidden or excluded items", nil
	}
	if trash {
		return "", Trash(p)
	}
	return "", os.Remove(p)
}

// ValidName checks a new file or folder name.
func ValidName(name string) error {
	switch {
	case strings.TrimSpace(name) == "":
		return errors.New("the name is empty")
	case name == "." || name == "..":
		return fmt.Errorf("%q isn't allowed as a name", name)
	case strings.ContainsAny(name, `/\`) || strings.ContainsRune(name, 0):
		return errors.New("a name can't contain / or \\")
	}
	return nil
}

// Rename renames the file or folder at p to newName, in the same folder.
// It refuses to replace an existing item (a change of case only is
// allowed).
func Rename(p, newName string) error {
	if err := ValidName(newName); err != nil {
		return err
	}
	dst := filepath.Join(filepath.Dir(p), newName)
	if dst == p {
		return nil
	}
	if di, err := os.Lstat(dst); err == nil {
		si, err := os.Lstat(p)
		if err != nil || !os.SameFile(si, di) {
			return fmt.Errorf("%s already exists", newName)
		}
	}
	return os.Rename(p, dst)
}

// MakeDir creates a new folder (not its parents).
func MakeDir(p string) error {
	if err := ValidName(filepath.Base(p)); err != nil {
		return err
	}
	return os.Mkdir(p, 0o755)
}

// Touch sets a file's modification time.
func Touch(p string, t time.Time) error {
	return os.Chtimes(p, time.Now(), t)
}

// PlanCopy plans copying the entries with the given keys from one side to
// the other. A folder copies everything below it that isn't already the
// same, and creates its empty folders; a file selected directly is copied
// even if it's the same.
func (r *Result) PlanCopy(keys []string, from Side) []Action {
	r.mu.Lock()
	defer r.mu.Unlock()
	to := from.Other()
	var out []Action
	for _, k := range topmost(keys) {
		e := r.byKey[k]
		if e == nil || e.Item(from) == nil {
			continue
		}
		e.Walk(func(c *Entry) bool {
			src := c.Item(from)
			if src == nil {
				return false
			}
			if c.Dir() {
				if c.Item(to) == nil && !filesOn(c, from) {
					out = append(out, r.mkdir(c, from, "folder"))
				}
				return true
			}
			if c != e && (c.Status == Same || c.Status == Unimportant) {
				return false
			}
			if src.Err != "" {
				return false
			}
			out = append(out, r.copyAction(c, from, ""))
			return false
		})
	}
	return out
}

// filesOn reports whether a folder holds any file (at any depth) on side s.
func filesOn(e *Entry, s Side) bool {
	found := false
	e.Walk(func(c *Entry) bool {
		if found || c.Item(s) == nil {
			return false
		}
		if !c.Dir() {
			found = true
		}
		return !found
	})
	return found
}

func (r *Result) mkdir(e *Entry, from Side, reason string) Action {
	to := from.Other()
	rel := r.Dest(e, from)
	return Action{Kind: MkdirAction, Key: e.Key, Side: to, Dst: r.Abs(to, rel), Rel: rel, Dir: true, Reason: reason}
}

func (r *Result) copyAction(e *Entry, from Side, reason string) Action {
	to := from.Other()
	src := e.Item(from)
	rel := r.Dest(e, from)
	a := Action{Kind: CopyAction, Key: e.Key, Side: to, Src: r.Abs(from, src.Path), Dst: r.Abs(to, rel), Rel: rel, Size: src.Size, Overwrite: e.Item(to) != nil, Reason: reason}
	if e.Kind == LinkKind {
		a.Link, a.Size = src.Link, 0
	}
	if reason == "" {
		a.Reason = string(e.Status)
	}
	return a
}

// PlanCopyTo plans copying the entries with the given keys from one side
// into another folder, keeping their names and what's below them. Existing
// files there are marked as overwrites.
func (r *Result) PlanCopyTo(keys []string, from Side, destDir string) []Action {
	r.mu.Lock()
	defer r.mu.Unlock()
	// A copy into one of the compared trees is rescanned as a whole.
	side, key := Side(""), ""
	for _, s := range []Side{Left, Right} {
		if within(destDir, r.RootOf(s)) {
			side = s
		}
	}
	var out []Action
	for _, k := range topmost(keys) {
		e := r.byKey[k]
		if e == nil || e.Item(from) == nil || e.parent == nil {
			continue
		}
		base := path.Dir(e.Item(from).Path)
		e.Walk(func(c *Entry) bool {
			src := c.Item(from)
			if src == nil || src.Err != "" {
				return false
			}
			rel := strings.TrimPrefix(src.Path, base+"/")
			if base == "." {
				rel = src.Path
			}
			dst := filepath.Join(destDir, filepath.FromSlash(rel))
			_, err := os.Lstat(dst)
			exists := err == nil
			if c.Dir() {
				if !filesOn(c, from) {
					out = append(out, Action{Kind: MkdirAction, Key: key, Side: side, Dst: dst, Rel: dst, Dir: true, Reason: "folder"})
				}
				return true
			}
			a := Action{Kind: CopyAction, Key: key, Side: side, Src: r.Abs(from, src.Path), Dst: dst, Rel: dst, Size: src.Size, Overwrite: exists, Reason: "copy to"}
			if c.Kind == LinkKind {
				a.Link, a.Size = src.Link, 0
			}
			out = append(out, a)
			return false
		})
	}
	return out
}

// within reports whether p is root or inside it.
func within(p, root string) bool {
	rel, err := filepath.Rel(root, p)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// PlanDelete plans deleting the entries with the given keys on one side
// (folders with everything in them, including hidden and excluded items).
func (r *Result) PlanDelete(keys []string, side Side) []Action {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []Action
	for _, k := range topmost(keys) {
		e := r.byKey[k]
		if e == nil || e.parent == nil {
			continue
		}
		it := e.Item(side)
		if it == nil {
			continue
		}
		var size int64
		e.Walk(func(c *Entry) bool {
			if ci := c.Item(side); ci != nil && !c.Dir() {
				size += ci.Size
			}
			return true
		})
		out = append(out, Action{Kind: DeleteAction, Key: e.Key, Side: side, Dst: r.Abs(side, it.Path), Rel: it.Path, Dir: e.Dir(), Size: size, Reason: "delete"})
	}
	return out
}
