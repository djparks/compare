package fsx

import (
	"fmt"
	"io"
	"slices"
	"time"
)

// SyncMode is the direction and kind of a folder sync.
type SyncMode string

const (
	// UpdateRight copies files that are new or newer on the left to the
	// right. Nothing is deleted, and newer files on the right are kept.
	UpdateRight SyncMode = "update-right"
	UpdateLeft  SyncMode = "update-left"
	// UpdateBoth copies new and newer files in both directions.
	UpdateBoth SyncMode = "update-both"
	// MirrorRight makes the right side match the left: it copies every
	// different or left-only file, and deletes what exists only on the
	// right.
	MirrorRight SyncMode = "mirror-right"
	MirrorLeft  SyncMode = "mirror-left"
)

// ParseSyncMode checks a mode name.
func ParseSyncMode(s string) (SyncMode, error) {
	m := SyncMode(s)
	if slices.Contains([]SyncMode{UpdateRight, UpdateLeft, UpdateBoth, MirrorRight, MirrorLeft}, m) {
		return m, nil
	}
	return "", fmt.Errorf("unknown sync mode %q", s)
}

// Deletes reports whether the mode can delete files.
func (m SyncMode) Deletes() bool { return m == MirrorRight || m == MirrorLeft }

// SyncOptions control planning.
type SyncOptions struct {
	// CopyEmptyFolders also creates folders that hold no files.
	CopyEmptyFolders bool `json:"copyEmptyFolders"`
}

// Skip is an entry a sync leaves alone, with the reason.
type Skip struct {
	Key    string `json:"key"`
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

// SyncPlan is what a sync would do (a dry run).
type SyncPlan struct {
	Mode    SyncMode `json:"mode"`
	Actions []Action `json:"actions"`
	// Skipped lists differing files the sync won't touch: conflicts
	// (different, neither newer), files newer on the target side in an
	// update, and errors.
	Skipped []Skip `json:"skipped"`
}

// PlanSync plans a sync from the comparison's current state. Same and
// unimportant files are left alone.
func (r *Result) PlanSync(mode SyncMode, o SyncOptions) SyncPlan {
	r.mu.Lock()
	defer r.mu.Unlock()
	p := SyncPlan{Mode: mode, Actions: []Action{}, Skipped: []Skip{}}
	// Which ways files may flow, and which side may lose orphans.
	toRight := mode == UpdateRight || mode == UpdateBoth || mode == MirrorRight
	toLeft := mode == UpdateLeft || mode == UpdateBoth || mode == MirrorLeft
	var delOn Side
	switch mode {
	case MirrorRight:
		delOn = Right
	case MirrorLeft:
		delOn = Left
	}
	skip := func(e *Entry, why string) {
		it := e.Left
		if it == nil {
			it = e.Right
		}
		p.Skipped = append(p.Skipped, Skip{Key: e.Key, Path: it.Path, Reason: why})
	}
	var visit func(e *Entry)
	visit = func(e *Entry) {
		for _, c := range e.Children {
			switch {
			case c.Status == Error:
				skip(c, "can't be read")
			case c.Dir():
				switch {
				case c.Right == nil && toRight || c.Left == nil && toLeft:
					from := Left
					if c.Left == nil {
						from = Right
					}
					if o.CopyEmptyFolders && !filesOn(c, from) {
						p.Actions = append(p.Actions, r.mkdir(c, from, "empty folder"))
					}
					visit(c)
				case c.Left == nil && delOn == Right || c.Right == nil && delOn == Left:
					visit(c)
					it := c.Item(delOn)
					p.Actions = append(p.Actions, Action{Kind: RmdirAction, Key: c.Key, Side: delOn, Dst: r.Abs(delOn, it.Path), Rel: it.Path, Dir: true, Reason: string(c.Status)})
				default:
					if c.Left != nil && c.Right != nil {
						visit(c)
					}
				}
			case c.Status == LeftOnly && toRight:
				p.Actions = append(p.Actions, r.copyAction(c, Left, "left only"))
			case c.Status == RightOnly && toLeft:
				p.Actions = append(p.Actions, r.copyAction(c, Right, "right only"))
			case c.Status == RightOnly && delOn == Right, c.Status == LeftOnly && delOn == Left:
				it := c.Item(delOn)
				p.Actions = append(p.Actions, Action{Kind: DeleteAction, Key: c.Key, Side: delOn, Dst: r.Abs(delOn, it.Path), Rel: it.Path, Size: it.Size, Reason: string(c.Status)})
			case c.Status == Different:
				r.planDifferent(&p, c, mode, skip)
			}
		}
	}
	visit(r.Root)
	return p
}

func (r *Result) planDifferent(p *SyncPlan, c *Entry, mode SyncMode, skip func(*Entry, string)) {
	newer := map[Side]string{Left: "left is newer", Right: "right is newer", "": "different"}[c.Newer]
	switch mode {
	case MirrorRight:
		p.Actions = append(p.Actions, r.copyAction(c, Left, newer))
	case MirrorLeft:
		p.Actions = append(p.Actions, r.copyAction(c, Right, newer))
	case UpdateRight, UpdateLeft, UpdateBoth:
		from := Left
		if mode == UpdateLeft {
			from = Right
		}
		switch {
		case c.Newer == "":
			skip(c, "different, but neither is newer")
		case mode == UpdateBoth:
			p.Actions = append(p.Actions, r.copyAction(c, c.Newer, newer))
		case c.Newer == from:
			p.Actions = append(p.Actions, r.copyAction(c, from, newer))
		default:
			skip(c, newer+"; an update doesn't overwrite newer files")
		}
	}
}

// WriteLog writes a plain-text record of a run.
func WriteLog(w io.Writer, title string, started time.Time, out []Outcome) error {
	s := Summarize(out)
	if _, err := fmt.Fprintf(w, "%s\nStarted %s, took %s\n\n", title, started.Format(time.RFC3339), time.Since(started).Round(time.Millisecond)); err != nil {
		return err
	}
	for _, o := range out {
		a := o.Action
		status := "ok"
		switch {
		case o.Err != "":
			status = "ERROR: " + o.Err
		case o.Note != "":
			status = o.Note
		}
		target := a.Dst
		if a.Kind == CopyAction {
			target = a.Src + " -> " + a.Dst
		}
		if _, err := fmt.Fprintf(w, "%-6s %s  [%s]\n", a.Kind, target, status); err != nil {
			return err
		}
	}
	_, err := fmt.Fprintf(w, "\n%d copied (%d bytes), %d deleted, %d folders created, %d skipped, %d errors\n",
		s.Copied, s.Bytes, s.Deleted, s.Created, s.Skipped, s.Errors)
	return err
}
