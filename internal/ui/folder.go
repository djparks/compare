package ui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"compare/internal/fsx"
	"compare/internal/rules"
	"compare/internal/settings"
	"compare/internal/textio"
)

// folderCompare is an open folder comparison (or sync).
type folderCompare struct {
	left, right string
	kind        settings.Kind
	// session is the named session it's bound to ("" for the pair's
	// auto-saved session); filter (folder) and sync (sync) are view state
	// kept there.
	session string
	filter  string
	sync    *SyncChoices
	// roots are the folders actually compared: the paths themselves, or
	// for an archive, the temporary folder it was extracted to (empty until
	// the first scan). archive marks archive sides, which are read-only.
	roots   [2]string
	archive [2]bool
	// mu is held while the comparison scans or runs operations.
	mu   sync.Mutex
	opts fsx.Options
	res  *fsx.Result

	// cancel stops the scan or operation in progress.
	cmu    sync.Mutex
	cancel context.CancelFunc
}

// FolderRow is one row of the folder tree, in display order (each folder
// is followed by everything below it).
type FolderRow struct {
	Key   string `json:"key"`
	Name  string `json:"name"`
	Depth int    `json:"depth"`
	// End is the index after this row's subtree.
	End     int         `json:"end"`
	Dir     bool        `json:"dir"`
	Link    bool        `json:"link,omitempty"`
	Status  fsx.Status  `json:"status"`
	Newer   fsx.Side    `json:"newer,omitempty"`
	Aligned bool        `json:"aligned,omitempty"`
	Left    *fsx.Item   `json:"left"`
	Right   *fsx.Item   `json:"right"`
	Counts  *fsx.Counts `json:"counts,omitempty"`
}

// FolderView is the payload for a folder comparison tab.
type FolderView struct {
	ID     int         `json:"id"`
	Left   string      `json:"left"`
	Right  string      `json:"right"`
	Rows   []FolderRow `json:"rows"`
	Status fsx.Status  `json:"status"`
	// Roots are the folders compared (an archive's extraction folder),
	// for opening files; ReadOnly marks archive sides.
	Roots           [2]string   `json:"roots"`
	ReadOnly        [2]bool     `json:"readOnly"`
	Totals          fsx.Counts  `json:"totals"`
	CaseInsensitive bool        `json:"caseInsensitive"`
	Options         fsx.Options `json:"options"`
	Millis          int64       `json:"millis"`
	Notice          string      `json:"notice,omitempty"`
}

// FolderProgress is the "folder-progress" event.
type FolderProgress struct {
	ID int `json:"id"`
	fsx.Progress
}

// FolderProgressEvent is the name of the event carrying FolderProgress.
const FolderProgressEvent = "folder-progress"

// FolderOpen is the result of OpenFolder: the comparison's id and the
// state its session restores.
type FolderOpen struct {
	ID int `json:"id"`
	// Session is the named session it's bound to (nil when auto-saved).
	Session *SessionInfo `json:"session,omitempty"`
	// Filter is the folder tree filter to show ("" for the default).
	Filter string `json:"filter"`
	// Sync is a sync's saved choices (nil when none are saved).
	Sync *SyncChoices `json:"sync,omitempty"`
	// Options are the folder compare options it will scan with.
	Options fsx.Options `json:"options"`
	Notice  string      `json:"notice,omitempty"`
}

// OpenFolder registers a folder comparison (kind "folder") or sync ("sync")
// and records it in the recent list; call ScanFolder to compare.
// sessionID, when not "", is a named session to restore and keep up to
// date; otherwise the pair's auto-saved session is used.
func (a *App) OpenFolder(left, right string, kind settings.Kind, sessionID string) (*FolderOpen, error) {
	k, err := a.Classify(left, right)
	if err != nil {
		return nil, err
	}
	if k != settings.Folder {
		return nil, errors.New("choose two folders")
	}
	if kind != settings.Sync {
		kind = settings.Folder
	}
	st, _ := a.store.Settings()
	fc := &folderCompare{left: left, right: right, kind: kind, opts: st.Folder, session: sessionID}
	for i, p := range [2]string{left, right} {
		if fsx.IsArchive(p) {
			if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
				fc.archive[i] = true
				continue
			}
		}
		fc.roots[i] = p
	}
	x, swapped, found, notice := a.findSession(string(kind), left, right, sessionID)
	if notice != "" || !found || x.Name == "" {
		fc.session = ""
	}
	restore := func(o *fsx.Options) {
		if o == nil {
			return
		}
		fc.opts = *o
		if swapped {
			fc.opts.Align = swapPairs(fc.opts.Align)
		}
		fc.opts.Normalize()
	}
	if found {
		switch {
		case kind == settings.Folder && x.Folder != nil:
			restore(x.Folder.Options)
			fc.filter = x.Folder.Filter
		case kind == settings.Sync && x.Sync != nil:
			restore(x.Sync.Options)
			fc.sync = &SyncChoices{Mode: x.Sync.Mode, SyncOptions: x.Sync.SyncOptions, ApplyOptions: x.Sync.ApplyOptions}
			if swapped {
				fc.sync.Mode = swapMode(fc.sync.Mode)
			}
		}
	}
	a.addRecent(kind, left, right)
	a.mu.Lock()
	a.nextID++
	id := a.nextID
	a.folders[id] = fc
	a.mu.Unlock()
	res := &FolderOpen{ID: id, Filter: fc.filter, Sync: fc.sync, Options: fc.opts, Notice: notice}
	if fc.session != "" {
		res.Session = namedInfo(x)
	}
	return res, nil
}

func (a *App) folder(id int) (*folderCompare, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	fc := a.folders[id]
	if fc == nil {
		return nil, errors.New("this folder comparison is no longer open; reopen it")
	}
	return fc, nil
}

// CloseFolder forgets a folder comparison, stopping any work in progress.
func (a *App) CloseFolder(id int) {
	a.mu.Lock()
	fc := a.folders[id]
	delete(a.folders, id)
	a.mu.Unlock()
	if fc != nil {
		fc.stop()
		fc.mu.Lock()
		fc.removeExtracted()
		fc.mu.Unlock()
	}
}

// removeExtracted deletes archive sides' temporary folders. fc.mu must be
// held.
func (fc *folderCompare) removeExtracted() {
	for i := range fc.roots {
		if fc.archive[i] && fc.roots[i] != "" {
			_ = os.RemoveAll(fc.roots[i])
			fc.roots[i] = ""
		}
	}
}

// extract unpacks archive sides that aren't yet. fc.mu must be held.
func (fc *folderCompare) extract(ctx context.Context, progress func(fsx.Progress)) error {
	for i, p := range [2]string{fc.left, fc.right} {
		if !fc.archive[i] || fc.roots[i] != "" {
			continue
		}
		if progress != nil {
			progress(fsx.Progress{Phase: "extract", Path: filepath.Base(p)})
		}
		dir, err := os.MkdirTemp("", "gocompare-archive-")
		if err != nil {
			return err
		}
		if err := fsx.ExtractArchive(ctx, p, dir); err != nil {
			_ = os.RemoveAll(dir)
			return fmt.Errorf("%s: %w", filepath.Base(p), err)
		}
		fc.roots[i] = dir
	}
	return nil
}

// writable refuses changes to an archive side.
func (fc *folderCompare) writable(s fsx.Side) error {
	i := 0
	if s == fsx.Right {
		i = 1
	}
	if fc.archive[i] {
		return fmt.Errorf("the %s side is an archive (%s), which can't be changed", s, filepath.Base([2]string{fc.left, fc.right}[i]))
	}
	return nil
}

// CancelFolder stops the scan or operation in progress, if any.
func (a *App) CancelFolder(id int) {
	if fc, err := a.folder(id); err == nil {
		fc.stop()
	}
}

func (fc *folderCompare) stop() {
	fc.cmu.Lock()
	defer fc.cmu.Unlock()
	if fc.cancel != nil {
		fc.cancel()
	}
}

// begin starts cancellable work; call the returned function when done.
func (fc *folderCompare) begin() (context.Context, func()) {
	ctx, cancel := context.WithCancel(context.Background())
	fc.cmu.Lock()
	fc.cancel = cancel
	fc.cmu.Unlock()
	return ctx, func() {
		fc.cmu.Lock()
		fc.cancel = nil
		fc.cmu.Unlock()
		cancel()
	}
}

// progress returns a callback that emits progress events at most every
// 100 ms.
func (a *App) progress(id int) func(fsx.Progress) {
	var last atomic.Int64
	return func(p fsx.Progress) {
		now := time.Now().UnixMilli()
		if prev := last.Load(); now-prev < 100 || !last.CompareAndSwap(prev, now) {
			return
		}
		a.emit(FolderProgressEvent, FolderProgress{ID: id, Progress: p})
	}
}

// ScanFolder compares the folders, with new options if opts isn't nil
// (otherwise the comparison's own). It blocks until done or cancelled.
func (a *App) ScanFolder(id int, opts *fsx.Options) (*FolderView, error) {
	fc, err := a.folder(id)
	if err != nil {
		return nil, err
	}
	fc.mu.Lock()
	defer fc.mu.Unlock()
	if opts != nil {
		align := fc.opts.Align
		fc.opts = *opts
		fc.opts.Align = align // pairs are changed with FolderAlign
		fc.opts.Normalize()
		_, _ = a.saveFolderState(fc) // best effort
	}
	st, _ := a.store.Settings()
	o := fc.opts
	o.Text = st.Compare
	o.Fallback, _ = textio.ParseEncoding(st.Fallback)
	// The Rules method uses each file's type (comments, ignore patterns),
	// as a text comparison of the pair would.
	o.RuleSet = func(p string) rules.RuleSet {
		rs, _ := ruleSet(st, p, p, cmpRules{})
		return rs
	}
	ctx, done := fc.begin()
	defer done()
	start := time.Now()
	if err := fc.extract(ctx, a.progress(id)); err != nil {
		if errors.Is(err, context.Canceled) {
			return nil, errors.New("cancelled")
		}
		return nil, err
	}
	res, err := fsx.Compare(ctx, fc.roots[0], fc.roots[1], o, a.progress(id))
	if errors.Is(err, context.Canceled) {
		return nil, errors.New("cancelled")
	}
	if err != nil {
		return nil, err
	}
	fc.res = res
	v := fc.view(id)
	v.Millis = time.Since(start).Milliseconds()
	if n := len(fc.opts.Align) - countAligned(v.Rows); n > 0 {
		v.Notice = plural(n, "folder alignment", "folder alignments") + " couldn't be applied (the items are missing or in different folders)"
	}
	return v, nil
}

func countAligned(rows []FolderRow) int {
	n := 0
	for _, r := range rows {
		if r.Aligned {
			n++
		}
	}
	return n
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// view flattens the result into rows. fc.mu must be held.
func (fc *folderCompare) view(id int) *FolderView {
	r := fc.res
	v := &FolderView{ID: id, Left: fc.left, Right: fc.right, Roots: fc.roots, ReadOnly: fc.archive, Status: r.Root.Status, Totals: r.Root.Counts,
		CaseInsensitive: r.CaseInsensitive, Options: fc.opts, Rows: []FolderRow{}}
	var add func(e *fsx.Entry, depth int)
	add = func(e *fsx.Entry, depth int) {
		i := len(v.Rows)
		row := FolderRow{Key: e.Key, Name: e.Name, Depth: depth, Dir: e.Dir(), Link: e.Kind == fsx.LinkKind,
			Status: e.Status, Newer: e.Newer, Aligned: e.Aligned, Left: e.Left, Right: e.Right}
		if e.Dir() {
			c := e.Counts
			row.Counts = &c
		}
		v.Rows = append(v.Rows, row)
		for _, c := range e.Children {
			add(c, depth+1)
		}
		v.Rows[i].End = len(v.Rows)
	}
	for _, c := range r.Root.Children {
		add(c, 0)
	}
	return v
}

// rescan refreshes entries after an operation and returns the new view.
// fc.mu must be held.
func (a *App) rescan(id int, fc *folderCompare, keys []string) (*FolderView, error) {
	ctx, done := fc.begin()
	defer done()
	if err := fc.res.Rescan(ctx, keys, a.progress(id)); err != nil {
		return nil, err
	}
	return fc.view(id), nil
}

func (fc *folderCompare) result() (*fsx.Result, error) {
	if fc.res == nil {
		return nil, errors.New("the folders haven't been compared yet")
	}
	return fc.res, nil
}

func parseSide(s string) (fsx.Side, error) {
	switch fsx.Side(s) {
	case fsx.Left, fsx.Right:
		return fsx.Side(s), nil
	}
	return "", fmt.Errorf("unknown side %q", s)
}

// PlanRequest asks FolderPlan what an operation would do.
type PlanRequest struct {
	// Op is "copy" (to the other side), "copy-to" (into Dest), "delete" or
	// "sync".
	Op   string   `json:"op"`
	Keys []string `json:"keys"`
	// Side is the side copied from, or deleted on.
	Side string `json:"side"`
	Dest string `json:"dest"`
	// Mode and Sync configure "sync".
	Mode string          `json:"mode"`
	Sync fsx.SyncOptions `json:"sync"`
}

// FolderPlan plans an operation without changing anything (a preview).
func (a *App) FolderPlan(id int, req PlanRequest) (*fsx.SyncPlan, error) {
	fc, err := a.folder(id)
	if err != nil {
		return nil, err
	}
	fc.mu.Lock()
	defer fc.mu.Unlock()
	r, err := fc.result()
	if err != nil {
		return nil, err
	}
	plan := &fsx.SyncPlan{Skipped: []fsx.Skip{}}
	switch req.Op {
	case "sync":
		mode, err := fsx.ParseSyncMode(req.Mode)
		if err != nil {
			return nil, err
		}
		writes := map[fsx.SyncMode][]fsx.Side{
			fsx.UpdateRight: {fsx.Right}, fsx.MirrorRight: {fsx.Right},
			fsx.UpdateLeft: {fsx.Left}, fsx.MirrorLeft: {fsx.Left}, fsx.UpdateBoth: {fsx.Left, fsx.Right},
		}[mode]
		for _, s := range writes {
			if err := fc.writable(s); err != nil {
				return nil, err
			}
		}
		p := r.PlanSync(mode, req.Sync)
		plan = &p
	case "copy", "copy-to", "delete":
		side, err := parseSide(req.Side)
		if err != nil {
			return nil, err
		}
		switch req.Op {
		case "copy":
			err = fc.writable(side.Other())
		case "delete":
			err = fc.writable(side)
		}
		if err != nil {
			return nil, err
		}
		switch req.Op {
		case "copy":
			plan.Actions = r.PlanCopy(req.Keys, side)
		case "copy-to":
			if req.Dest == "" {
				return nil, errors.New("choose a folder to copy to")
			}
			if fi, err := os.Stat(req.Dest); err != nil || !fi.IsDir() {
				return nil, fmt.Errorf("%s isn't a folder", req.Dest)
			}
			plan.Actions = r.PlanCopyTo(req.Keys, side, req.Dest)
		case "delete":
			plan.Actions = r.PlanDelete(req.Keys, side)
		}
	default:
		return nil, fmt.Errorf("unknown operation %q", req.Op)
	}
	if plan.Actions == nil {
		plan.Actions = []fsx.Action{}
	}
	return plan, nil
}

// ApplyResult is the outcome of FolderApply.
type ApplyResult struct {
	Outcomes []fsx.Outcome `json:"outcomes"`
	Summary  fsx.Summary   `json:"summary"`
	// Log is the file the run was recorded in ("" if it couldn't be
	// written).
	Log  string      `json:"log"`
	View *FolderView `json:"view"`
}

// FolderApply runs planned actions (from FolderPlan), continuing past
// errors, then refreshes what they touched. title names the run in its
// log.
func (a *App) FolderApply(id int, actions []fsx.Action, o fsx.ApplyOptions, title string) (*ApplyResult, error) {
	fc, err := a.folder(id)
	if err != nil {
		return nil, err
	}
	fc.mu.Lock()
	defer fc.mu.Unlock()
	r, err := fc.result()
	if err != nil {
		return nil, err
	}
	for _, act := range actions {
		if err := checkAction(r, act); err != nil {
			return nil, err
		}
		if act.Side != "" {
			if err := fc.writable(act.Side); err != nil {
				return nil, err
			}
		}
	}
	ctx, done := fc.begin()
	start := time.Now()
	out := fsx.Apply(ctx, actions, o, a.progress(id))
	done()
	res := &ApplyResult{Outcomes: out, Summary: fsx.Summarize(out)}
	res.Log = a.writeLog(title, start, out)
	var keys []string
	for _, act := range actions {
		if act.Side != "" {
			keys = append(keys, act.Key)
		}
	}
	if len(keys) > 0 {
		if res.View, err = a.rescan(id, fc, keys); err != nil {
			return nil, err
		}
	} else {
		res.View = fc.view(id)
	}
	return res, nil
}

// checkAction makes sure an action only touches the compared folders (or,
// for a "copy to", reads from them).
func checkAction(r *fsx.Result, act fsx.Action) error {
	inside := func(p string, s fsx.Side) bool {
		rel, err := filepath.Rel(r.RootOf(s), p)
		return err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
	}
	switch {
	case act.Side != "" && !inside(act.Dst, act.Side):
		return fmt.Errorf("%s is outside the %s folder", act.Dst, act.Side)
	case act.Kind == fsx.CopyAction && act.Link == "" && !inside(act.Src, fsx.Left) && !inside(act.Src, fsx.Right):
		return fmt.Errorf("%s is outside the compared folders", act.Src)
	case act.Side == "" && act.Kind != fsx.CopyAction && act.Kind != fsx.MkdirAction:
		return errors.New("only copies can go outside the compared folders")
	}
	return nil
}

// maxLogs is how many operation logs are kept.
const maxLogs = 50

var unsafeName = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// writeLog records a run in the settings folder's logs folder and returns
// the file's path ("" if it couldn't be written).
func (a *App) writeLog(title string, start time.Time, out []fsx.Outcome) string {
	if len(out) == 0 {
		return ""
	}
	dir := filepath.Join(a.store.Dir(), "logs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return ""
	}
	name := start.Format("20060102-150405") + "-" + strings.Trim(unsafeName.ReplaceAllString(strings.ToLower(title), "-"), "-") + ".log"
	f, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		return ""
	}
	err = fsx.WriteLog(f, title, start, out)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return ""
	}
	// Keep the newest logs only.
	if list, err := os.ReadDir(dir); err == nil && len(list) > maxLogs {
		names := make([]string, 0, len(list))
		for _, e := range list {
			names = append(names, e.Name())
		}
		sort.Strings(names) // names start with the time
		for _, n := range names[:len(names)-maxLogs] {
			_ = os.Remove(filepath.Join(dir, n))
		}
	}
	return filepath.Join(dir, name)
}

// entry finds an entry and its item on one side.
func entryOn(r *fsx.Result, key string, side fsx.Side) (*fsx.Entry, *fsx.Item, error) {
	e := r.Find(key)
	if e == nil {
		return nil, nil, errors.New("that item isn't in the comparison any more; rescan")
	}
	it := e.Item(side)
	if it == nil {
		return nil, nil, fmt.Errorf("%s doesn't exist on the %s", e.Name, side)
	}
	return e, it, nil
}

// FolderRename renames an item on one side.
func (a *App) FolderRename(id int, side, key, name string) (*FolderView, error) {
	s, err := parseSide(side)
	if err != nil {
		return nil, err
	}
	fc, err := a.folder(id)
	if err != nil {
		return nil, err
	}
	fc.mu.Lock()
	defer fc.mu.Unlock()
	r, err := fc.result()
	if err != nil {
		return nil, err
	}
	if err := fc.writable(s); err != nil {
		return nil, err
	}
	e, it, err := entryOn(r, key, s)
	if err != nil {
		return nil, err
	}
	if e.Parent() == nil {
		return nil, errors.New("rename the compared folder itself in Finder or Explorer")
	}
	if err := fsx.Rename(r.Abs(s, it.Path), name); err != nil {
		return nil, err
	}
	// An alignment follows its item.
	newRel := path.Join(path.Dir(it.Path), name)
	changed := false
	for i, p := range fc.opts.Align {
		if s == fsx.Left && p.Left == it.Path {
			fc.opts.Align[i].Left, changed = newRel, true
		}
		if s == fsx.Right && p.Right == it.Path {
			fc.opts.Align[i].Right, changed = newRel, true
		}
	}
	if changed {
		r.SetAlign(fc.opts.Align)
		_, _ = a.saveFolderState(fc)
	}
	parentKey := e.Parent().Key
	ctx, done := fc.begin()
	defer done()
	if err := r.Rescan(ctx, []string{key}, a.progress(id)); err != nil {
		return nil, err
	}
	if changed {
		// The aligned pair is redone by rescanning its folder.
		if err := r.Rescan(ctx, []string{parentKey}, a.progress(id)); err != nil {
			return nil, err
		}
	} else if err := r.Add(ctx, parentKey, s, name, a.progress(id)); err != nil {
		return nil, err
	}
	return fc.view(id), nil
}

// FolderMakeDir creates a folder on one side inside the folder with key
// parentKey ("" for the top).
func (a *App) FolderMakeDir(id int, side, parentKey, name string) (*FolderView, error) {
	s, err := parseSide(side)
	if err != nil {
		return nil, err
	}
	fc, err := a.folder(id)
	if err != nil {
		return nil, err
	}
	fc.mu.Lock()
	defer fc.mu.Unlock()
	r, err := fc.result()
	if err != nil {
		return nil, err
	}
	if err := fc.writable(s); err != nil {
		return nil, err
	}
	_, it, err := entryOn(r, parentKey, s)
	if err != nil {
		return nil, err
	}
	if err := fsx.MakeDir(filepath.Join(r.Abs(s, it.Path), name)); err != nil {
		return nil, err
	}
	ctx, done := fc.begin()
	defer done()
	if err := r.Add(ctx, parentKey, s, name, a.progress(id)); err != nil {
		return nil, err
	}
	return fc.view(id), nil
}

// FolderTouch sets the modification time of items on one side: to now
// (mode "now") or to the other side's time ("other").
func (a *App) FolderTouch(id int, side string, keys []string, mode string) (*FolderView, error) {
	s, err := parseSide(side)
	if err != nil {
		return nil, err
	}
	fc, err := a.folder(id)
	if err != nil {
		return nil, err
	}
	fc.mu.Lock()
	defer fc.mu.Unlock()
	r, err := fc.result()
	if err != nil {
		return nil, err
	}
	if err := fc.writable(s); err != nil {
		return nil, err
	}
	now := time.Now()
	var errs []string
	for _, k := range keys {
		e, it, err := entryOn(r, k, s)
		if err != nil {
			errs = append(errs, err.Error())
			continue
		}
		t := now
		if mode == "other" {
			o := e.Item(s.Other())
			if o == nil {
				errs = append(errs, e.Name+" has no "+string(s.Other())+" side to copy the time from")
				continue
			}
			t = o.ModTime
		}
		if err := fsx.Touch(r.Abs(s, it.Path), t); err != nil {
			errs = append(errs, err.Error())
		}
	}
	v, err := a.rescan(id, fc, keys)
	if err != nil {
		return nil, err
	}
	v.Notice = strings.Join(errs, "\n")
	return v, nil
}

// FolderAlign pairs a left item with a right one (Align With). They must be
// the same kind and, unless the comparison is flattened, in the same
// folder. Older alignments of either item are replaced.
func (a *App) FolderAlign(id int, leftKey, rightKey string) (*FolderView, error) {
	fc, err := a.folder(id)
	if err != nil {
		return nil, err
	}
	fc.mu.Lock()
	defer fc.mu.Unlock()
	r, err := fc.result()
	if err != nil {
		return nil, err
	}
	le, li, err := entryOn(r, leftKey, fsx.Left)
	if err != nil {
		return nil, err
	}
	re, ri, err := entryOn(r, rightKey, fsx.Right)
	if err != nil {
		return nil, err
	}
	switch {
	case le.Kind != re.Kind:
		return nil, errors.New("align a file with a file, or a folder with a folder")
	case !r.Options.Flatten && le.Parent() != re.Parent():
		return nil, errors.New("both items must be in the same folder")
	}
	pairs := slices.DeleteFunc(slices.Clone(fc.opts.Align), func(p fsx.Pair) bool {
		return p.Left == li.Path || p.Right == ri.Path
	})
	fc.opts.Align = append(pairs, fsx.Pair{Left: li.Path, Right: ri.Path})
	return a.applyAlign(id, fc, le.Parent().Key)
}

// FolderUnalign removes the alignment of an aligned pair; key "" removes
// every alignment.
func (a *App) FolderUnalign(id int, key string) (*FolderView, error) {
	fc, err := a.folder(id)
	if err != nil {
		return nil, err
	}
	fc.mu.Lock()
	defer fc.mu.Unlock()
	r, err := fc.result()
	if err != nil {
		return nil, err
	}
	if key == "" {
		fc.opts.Align = []fsx.Pair{}
		return a.applyAlign(id, fc, "")
	}
	e := r.Find(key)
	if e == nil || !e.Aligned {
		return nil, errors.New("that item isn't aligned")
	}
	fc.opts.Align = slices.DeleteFunc(slices.Clone(fc.opts.Align), func(p fsx.Pair) bool {
		return p.Left == e.Left.Path && p.Right == e.Right.Path
	})
	return a.applyAlign(id, fc, e.Parent().Key)
}

// applyAlign saves the alignments and redoes the folder they affect.
func (a *App) applyAlign(id int, fc *folderCompare, parentKey string) (*FolderView, error) {
	fc.res.SetAlign(fc.opts.Align)
	_, _ = a.saveFolderState(fc)
	return a.rescan(id, fc, []string{parentKey})
}

// closeFolders forgets every folder comparison.
func (a *App) closeFolders() {
	a.mu.Lock()
	ids := make([]int, 0, len(a.folders))
	for id := range a.folders {
		ids = append(ids, id)
	}
	a.mu.Unlock()
	for _, id := range ids {
		a.CloseFolder(id)
	}
}
