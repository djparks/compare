package ui

import (
	"fmt"
	"path/filepath"
	"time"

	"compare/internal/session"
	"compare/internal/settings"
	"compare/internal/table"
	"compare/internal/textio"
)

// TableView is the payload for a table comparison tab.
type TableView struct {
	Left      FileInfo      `json:"left"`
	Right     FileInfo      `json:"right"`
	LeftData  *table.Table  `json:"leftData"`
	RightData *table.Table  `json:"rightData"`
	Result    table.Result  `json:"result"`
	Options   table.Options `json:"options"`
	// Filter is the saved row filter.
	Filter string `json:"filter"`
	// Session is the named session it's bound to (nil when auto-saved).
	Session *SessionInfo `json:"session,omitempty"`
	Notice  string       `json:"notice,omitempty"`
	Millis  int64        `json:"millis"`
}

// TableRequest asks CompareTable for a comparison.
type TableRequest struct {
	Left  string `json:"left"`
	Right string `json:"right"`
	// Options, when not nil, replace the session's (and are saved there).
	Options *table.Options `json:"options"`
	// Filter, when not nil, is saved as the row filter.
	Filter *string `json:"filter"`
	// Session is a named session to use ("" for the pair's auto-saved one).
	Session string `json:"session"`
}

// CompareTable loads and compares two tables, with the session's options
// (or new ones, which are saved). It records the pair in the recent list.
func (a *App) CompareTable(req TableRequest) (*TableView, error) {
	st, _ := a.store.Settings()
	fallback, _ := textio.ParseEncoding(st.Fallback)
	x, swapped, found, notice := a.findSession(session.Table, req.Left, req.Right, req.Session)
	sid := req.Session
	if notice != "" || !found || x.Name == "" {
		sid = ""
	}
	o := table.DefaultOptions()
	filter := ""
	if found && x.Table != nil {
		o, filter = x.Table.Options, x.Table.Filter
		if swapped {
			// Key columns are indexes into the combined columns, which
			// follow the left table: keep them only if both headers match.
			o.Keys = nil
		}
	}
	if req.Options != nil {
		o = *req.Options
	}
	if req.Filter != nil {
		filter = *req.Filter
	}
	if o.Keys == nil {
		o.Keys = []int{}
	}
	start := time.Now()
	lt, err := table.Load(req.Left, o, fallback)
	if err != nil {
		return nil, describe("left", req.Left, err)
	}
	rt, err := table.Load(req.Right, o, fallback)
	if err != nil {
		return nil, describe("right", req.Right, err)
	}
	res := table.Compare(lt, rt, o)
	v := &TableView{
		Left: tableInfo(req.Left, lt), Right: tableInfo(req.Right, rt), LeftData: lt, RightData: rt,
		Result: res, Options: o, Filter: filter, Notice: notice, Millis: time.Since(start).Milliseconds(),
	}
	if res.DuplicateKeys > 0 && len(o.Keys) > 0 {
		v.Notice = join(v.Notice, fmt.Sprintf("%d rows repeat a key; they're paired in order.", res.DuplicateKeys))
	}
	saved, err := a.sessions.Update(sid, session.Table, req.Left, req.Right, func(s *session.Session) {
		s.Table = &session.TableState{Options: o, Filter: filter}
	})
	if err == nil && sid != "" {
		v.Session = namedInfo(saved)
	}
	a.addRecent(settings.Table, req.Left, req.Right)
	return v, nil
}

func tableInfo(p string, t *table.Table) FileInfo {
	return FileInfo{Path: p, Name: filepath.Base(p), Lines: len(t.Rows)}
}

// SaveTableSession saves a table comparison (its paths and options) as a
// named session.
func (a *App) SaveTableSession(left, right string, opts table.Options, filter, name, group string) (*SessionInfo, error) {
	cur, err := a.sessions.Update("", session.Table, left, right, func(s *session.Session) {
		s.Table = &session.TableState{Options: opts, Filter: filter}
	})
	if err != nil {
		return nil, err
	}
	x, err := a.sessions.SaveAs(cur.ID, name, group)
	if err != nil {
		return nil, err
	}
	return namedInfo(x), nil
}
