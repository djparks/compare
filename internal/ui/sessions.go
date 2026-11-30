package ui

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"compare/internal/fsx"
	"compare/internal/session"
	"compare/internal/settings"
)

// Sessions (Plan.md Phase 8). Every open comparison is bound to a session
// record: a named session it was opened from or saved as, or (unnamed) the
// pair's auto-saved session. Its state is written there as it changes, so
// reopening the pair, or the named session, restores it.

// SessionInfo describes a named session for the session list.
type SessionInfo struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Group    string    `json:"group"`
	Kind     string    `json:"kind"`
	Left     string    `json:"left"`
	Right    string    `json:"right"`
	Modified time.Time `json:"modified"`
}

func infoOf(x session.Session) SessionInfo {
	return SessionInfo{ID: x.ID, Name: x.Name, Group: x.Group, Kind: x.Kind, Left: x.Left, Right: x.Right, Modified: x.Modified}
}

// namedInfo returns a session's info if it's named (nil for auto-saved).
func namedInfo(x session.Session) *SessionInfo {
	if x.Name == "" {
		return nil
	}
	i := infoOf(x)
	return &i
}

// findSession looks up the session to restore for a comparison: the named
// session id (if it still exists) or the pair's auto-saved one. swapped is
// set when it was stored for the paths the other way round. notice explains
// a named session that's gone.
func (a *App) findSession(kind, left, right, id string) (x session.Session, swapped, ok bool, notice string) {
	if id != "" {
		x, err := a.sessions.Get(id)
		if err == nil {
			return x, x.Swapped(left, right), true, ""
		}
		notice = "The session this tab was opened from no longer exists; its changes are kept for this pair of paths instead."
	}
	x, swapped, ok, _ = a.sessions.Auto(kind, left, right)
	return x, swapped, ok, notice
}

// Sessions returns the named sessions, sorted by group and name.
func (a *App) Sessions() ([]SessionInfo, error) {
	list, err := a.sessions.Named()
	if err != nil {
		return nil, err
	}
	out := make([]SessionInfo, len(list))
	for i, x := range list {
		out[i] = infoOf(x)
	}
	return out, nil
}

// SaveSession saves an open comparison (compareID, of kind "text",
// "folder" or "sync") as a new named session, and binds it there: later
// changes go to the new session.
func (a *App) SaveSession(kind string, compareID int, name, group string) (*SessionInfo, error) {
	var current session.Session
	var err error
	switch kind {
	case string(settings.Text):
		c, e := a.compare(compareID)
		if e != nil {
			return nil, e
		}
		c.mu.Lock()
		defer c.mu.Unlock()
		if current, err = a.remember(c); err != nil {
			return nil, err
		}
		x, err := a.sessions.SaveAs(current.ID, name, group)
		if err != nil {
			return nil, err
		}
		c.session = x.ID
		return namedInfo(x), nil
	case string(settings.Folder), string(settings.Sync):
		fc, e := a.folder(compareID)
		if e != nil {
			return nil, e
		}
		fc.mu.Lock()
		defer fc.mu.Unlock()
		if current, err = a.saveFolderState(fc); err != nil {
			return nil, err
		}
		x, err := a.sessions.SaveAs(current.ID, name, group)
		if err != nil {
			return nil, err
		}
		fc.session = x.ID
		return namedInfo(x), nil
	}
	return nil, fmt.Errorf("unknown comparison kind %q", kind)
}

// RenameSession changes a named session's name and group.
func (a *App) RenameSession(id, name, group string) (*SessionInfo, error) {
	x, err := a.sessions.Rename(id, name, group)
	if err != nil {
		return nil, err
	}
	return namedInfo(x), nil
}

// DeleteSession deletes a named session. Open comparisons bound to it go on
// with their pair's auto-saved session.
func (a *App) DeleteSession(id string) error {
	if err := a.sessions.Delete(id); err != nil {
		return err
	}
	a.mu.Lock()
	texts := make([]*textCompare, 0, len(a.compares))
	for _, c := range a.compares {
		texts = append(texts, c)
	}
	folders := make([]*folderCompare, 0, len(a.folders))
	for _, fc := range a.folders {
		folders = append(folders, fc)
	}
	a.mu.Unlock()
	for _, c := range texts {
		c.mu.Lock()
		if c.session == id {
			c.session = ""
		}
		c.mu.Unlock()
	}
	for _, fc := range folders {
		fc.mu.Lock()
		if fc.session == id {
			fc.session = ""
		}
		fc.mu.Unlock()
	}
	return nil
}

// OpenSession returns the tab to open for a named session.
func (a *App) OpenSession(id string) (*TabSpec, error) {
	x, err := a.sessions.Get(id)
	if err != nil {
		return nil, err
	}
	return sessionTab(x), nil
}

func sessionTab(x session.Session) *TabSpec {
	return &TabSpec{Kind: settings.Kind(x.Kind), Left: x.Left, Right: x.Right, Session: x.ID, Title: x.Name}
}

// --- per-kind state --------------------------------------------------------

// swapPairs swaps Align With pairs' sides.
func swapPairs(pairs []fsx.Pair) []fsx.Pair {
	out := make([]fsx.Pair, len(pairs))
	for i, p := range pairs {
		out[i] = fsx.Pair{Left: p.Right, Right: p.Left}
	}
	return out
}

// swapMode turns a sync direction around.
func swapMode(m string) string {
	switch fsx.SyncMode(m) {
	case fsx.UpdateRight:
		return string(fsx.UpdateLeft)
	case fsx.UpdateLeft:
		return string(fsx.UpdateRight)
	case fsx.MirrorRight:
		return string(fsx.MirrorLeft)
	case fsx.MirrorLeft:
		return string(fsx.MirrorRight)
	}
	return m
}

// SyncChoices are a sync tab's choices, saved in its session.
type SyncChoices struct {
	Mode string `json:"mode"`
	fsx.SyncOptions
	fsx.ApplyOptions
}

// saveFolderState writes a folder comparison's or sync's state to its
// session and returns the session. fc.mu must be held.
func (a *App) saveFolderState(fc *folderCompare) (session.Session, error) {
	opts := fc.opts
	opts.Align = slices.Clone(opts.Align)
	fill := func(x *session.Session) {
		if fc.kind == settings.Sync {
			st := session.SyncState{Options: &opts}
			if fc.sync != nil {
				st.Mode, st.SyncOptions, st.ApplyOptions = fc.sync.Mode, fc.sync.SyncOptions, fc.sync.ApplyOptions
			}
			x.Sync = &st
		} else {
			x.Folder = &session.FolderState{Options: &opts, Filter: fc.filter}
		}
	}
	x, err := a.sessions.Update(fc.session, string(fc.kind), fc.left, fc.right, fill)
	if errors.Is(err, session.ErrNotFound) && fc.session != "" {
		fc.session = "" // the named session was deleted: keep the pair's state
		x, err = a.sessions.Update("", string(fc.kind), fc.left, fc.right, fill)
	}
	return x, err
}

// SetFolderFilter remembers a folder comparison's tree filter.
func (a *App) SetFolderFilter(id int, filter string) error {
	fc, err := a.folder(id)
	if err != nil {
		return err
	}
	fc.mu.Lock()
	defer fc.mu.Unlock()
	fc.filter = filter
	_, err = a.saveFolderState(fc)
	return err
}

// SetSyncChoices remembers a sync tab's mode and options.
func (a *App) SetSyncChoices(id int, ch SyncChoices) error {
	if _, err := fsx.ParseSyncMode(ch.Mode); err != nil {
		return err
	}
	fc, err := a.folder(id)
	if err != nil {
		return err
	}
	fc.mu.Lock()
	defer fc.mu.Unlock()
	fc.sync = &ch
	_, err = a.saveFolderState(fc)
	return err
}

// SetTextView remembers a text comparison's view filter and Minor toggle.
func (a *App) SetTextView(id int, filter string, minor bool) error {
	c, err := a.compare(id)
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.filter, c.minor = filter, minor
	_, err = a.remember(c)
	return err
}
