package session

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"compare/internal/fsx"
	"compare/internal/table"
)

// SchemaVersion is the version of sessions.json this code writes. Bump it
// when the format changes incompatibly, and add an upgrade from the old
// version to upgrades (plus a golden test for it).
//
// Version 0 is the format before sessions existed: per-pair memory in
// constraints.json (file pairs) and folders.json (folder alignments). It is
// migrated the first time sessions.json is needed.
const SchemaVersion = 1

// MaxAuto caps the auto-saved (unnamed) sessions; the least recently used
// are forgotten first. Named sessions are never dropped.
const MaxAuto = 200

// MaxPairs is the old name of MaxAuto.
const MaxPairs = MaxAuto

const sessionsFile = "sessions.json"

// Kinds of session (the same names as settings.Kind).
const (
	Text   = "text"
	Folder = "folder"
	Sync   = "sync"
	Table  = "table"
)

// Session is one comparison's saved state. A session without a name is
// auto-saved: there is one per kind and pair of paths, and it's restored
// whenever that pair is opened again. A named session is saved on purpose
// and opened by name.
type Session struct {
	ID string `json:"id"`
	// Name is "" for an auto-saved session.
	Name string `json:"name,omitempty"`
	// Group is an optional folder for organizing named sessions.
	Group    string    `json:"group,omitempty"`
	Kind     string    `json:"kind"`
	Left     string    `json:"left"`
	Right    string    `json:"right"`
	Created  time.Time `json:"created"`
	Modified time.Time `json:"modified"`

	Text   *TextState   `json:"text,omitempty"`
	Folder *FolderState `json:"folder,omitempty"`
	Sync   *SyncState   `json:"sync,omitempty"`
	Table  *TableState  `json:"table,omitempty"`
}

// TableState is a table comparison's options (key columns, delimiter, …).
type TableState struct {
	Options table.Options `json:"options"`
	// Filter is the row filter ("all", "diffs", "same", "orphans").
	Filter string `json:"filter,omitempty"`
}

// TextState is a text comparison's state: alignments, isolations and rules
// (by content, see Constraints), and the view filter.
type TextState struct {
	Constraints
	// Filter is the view filter ("all", "diffs", "same" or "context").
	Filter string `json:"filter,omitempty"`
	// Minor counts unimportant differences as differences.
	Minor bool `json:"minor,omitempty"`
	// Bookmarks are bookmarked lines, by content.
	Bookmarks []Bookmark `json:"bookmarks,omitempty"`
}

// Bookmark is a bookmarked line on one side ("left" or "right").
type Bookmark struct {
	Side string  `json:"side"`
	Line LineRef `json:"line"`
}

// FolderState is a folder comparison's state.
type FolderState struct {
	// Options are the compare options, including Align With pairs.
	Options *fsx.Options `json:"options,omitempty"`
	// Filter is the tree filter ("all", "diffs", "orphans", …).
	Filter string `json:"filter,omitempty"`
}

// SyncState is a folder sync's choices.
type SyncState struct {
	Mode string `json:"mode"`
	fsx.SyncOptions
	fsx.ApplyOptions
	// Options are the folder compare options it scans with.
	Options *fsx.Options `json:"options,omitempty"`
}

type sessionsData struct {
	Version  int       `json:"version"`
	Sessions []Session `json:"sessions"`
}

// Store keeps sessions in sessions.json in a folder (the settings folder).
// It is safe for concurrent use.
type Store struct {
	dir string
	mu  sync.Mutex
}

// Open returns a store in dir. Nothing is read until it is used.
func Open(dir string) *Store { return &Store{dir: dir} }

// ErrNotFound is returned for a session that doesn't exist.
var ErrNotFound = errors.New("there is no such session")

// load reads all sessions, migrating older formats. s.mu must be held.
func (s *Store) load() ([]Session, error) {
	b, err := os.ReadFile(filepath.Join(s.dir, sessionsFile))
	if errors.Is(err, fs.ErrNotExist) {
		return s.migrateLegacy()
	}
	if err != nil {
		return nil, err
	}
	list, err := decode(b)
	if err != nil {
		return nil, fmt.Errorf("%s couldn't be read (fix or remove it): %w", filepath.Join(s.dir, sessionsFile), err)
	}
	return list, nil
}

// upgrades[v] turns a version v file into version v+1. Version 0 has no
// sessions.json (see migrateLegacy), so the list starts at 1.
var upgrades = map[int]func(json.RawMessage) (json.RawMessage, error){}

// decode parses sessions.json of any known version.
func decode(b []byte) ([]Session, error) {
	var head struct {
		Version int `json:"version"`
	}
	if err := json.Unmarshal(b, &head); err != nil {
		return nil, err
	}
	switch {
	case head.Version > SchemaVersion:
		return nil, fmt.Errorf("it was written by a newer gocompare (format %d; this one reads up to %d)", head.Version, SchemaVersion)
	case head.Version < 1:
		return nil, fmt.Errorf("unknown format version %d", head.Version)
	}
	raw := json.RawMessage(b)
	for v := head.Version; v < SchemaVersion; v++ {
		up, ok := upgrades[v]
		if !ok {
			return nil, fmt.Errorf("no upgrade from format %d", v)
		}
		var err error
		if raw, err = up(raw); err != nil {
			return nil, fmt.Errorf("upgrading from format %d: %w", v, err)
		}
	}
	var d sessionsData
	if err := json.Unmarshal(raw, &d); err != nil {
		return nil, err
	}
	return d.Sessions, nil
}

func (s *Store) save(list []Session) error {
	if list == nil {
		list = []Session{}
	}
	return s.writeFile(sessionsFile, sessionsData{Version: SchemaVersion, Sessions: list})
}

// --- version 0: constraints.json and folders.json --------------------------

const (
	constraintsFile = "constraints.json"
	foldersFile     = "folders.json"
)

type legacyPair struct {
	Left        string      `json:"left"`
	Right       string      `json:"right"`
	Used        time.Time   `json:"used"`
	Constraints Constraints `json:"constraints"`
}

type legacyFolder struct {
	Left  string       `json:"left"`
	Right string       `json:"right"`
	Used  time.Time    `json:"used"`
	Pairs []FolderPair `json:"pairs"`
}

// FolderPair is a version 0 folder alignment (fsx.Pair now).
type FolderPair struct {
	Left  string `json:"left"`
	Right string `json:"right"`
}

// MigrateLegacy converts the version 0 files' contents into auto-saved
// sessions. It is exported for the golden tests.
func MigrateLegacy(constraintsJSON, foldersJSON []byte) ([]Session, error) {
	var out []Session
	if len(constraintsJSON) > 0 {
		var f struct {
			Pairs []legacyPair `json:"pairs"`
		}
		if err := json.Unmarshal(constraintsJSON, &f); err != nil {
			return nil, fmt.Errorf("%s: %w", constraintsFile, err)
		}
		for _, p := range f.Pairs {
			if p.Constraints.IsZero() {
				continue
			}
			out = append(out, Session{
				ID: legacyID(Text, p.Left, p.Right), Kind: Text, Left: p.Left, Right: p.Right,
				Created: p.Used, Modified: p.Used, Text: &TextState{Constraints: p.Constraints},
			})
		}
	}
	if len(foldersJSON) > 0 {
		var f struct {
			Folders []legacyFolder `json:"folders"`
		}
		if err := json.Unmarshal(foldersJSON, &f); err != nil {
			return nil, fmt.Errorf("%s: %w", foldersFile, err)
		}
		for _, p := range f.Folders {
			if len(p.Pairs) == 0 {
				continue
			}
			o := fsx.DefaultOptions()
			for _, fp := range p.Pairs {
				o.Align = append(o.Align, fsx.Pair{Left: fp.Left, Right: fp.Right})
			}
			out = append(out, Session{
				ID: legacyID(Folder, p.Left, p.Right), Kind: Folder, Left: p.Left, Right: p.Right,
				Created: p.Used, Modified: p.Used, Folder: &FolderState{Options: &o},
			})
		}
	}
	return out, nil
}

// legacyID gives migrated sessions stable IDs, so migrating twice (say, by
// two copies of the app) produces the same file.
func legacyID(kind, left, right string) string {
	h := uint64(14695981039346656037)
	for _, c := range []byte(kind + "\x00" + left + "\x00" + right) {
		h ^= uint64(c)
		h *= 1099511628211
	}
	return fmt.Sprintf("m%015x", h&(1<<60-1))
}

// migrateLegacy builds the session list from version 0 files, if any, and
// writes sessions.json. The old files are left in place (unused). s.mu
// must be held.
func (s *Store) migrateLegacy() ([]Session, error) {
	read := func(name string) []byte {
		b, _ := os.ReadFile(filepath.Join(s.dir, name))
		return b
	}
	c, f := read(constraintsFile), read(foldersFile)
	if c == nil && f == nil {
		return nil, nil
	}
	list, err := MigrateLegacy(c, f)
	if err != nil {
		// Old per-pair memory isn't worth failing over.
		return nil, nil
	}
	if err := s.save(list); err != nil {
		return nil, err
	}
	return list, nil
}

// --- reading -----------------------------------------------------------------

// Named returns the named sessions, sorted by group and name.
func (s *Store) Named() ([]Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.load()
	if err != nil {
		return nil, err
	}
	out := []Session{}
	for _, x := range list {
		if x.Name != "" {
			out = append(out, x)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		gi, gj := strings.ToLower(out[i].Group), strings.ToLower(out[j].Group)
		if gi != gj {
			return gi < gj
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}

// Get returns a session by ID.
func (s *Store) Get(id string) (Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.load()
	if err != nil {
		return Session{}, err
	}
	for _, x := range list {
		if x.ID == id {
			return x, nil
		}
	}
	return Session{}, ErrNotFound
}

// FindName returns the named session with this name (ignoring case) or
// ID.
func (s *Store) FindName(name string) (Session, error) {
	list, err := s.Named()
	if err != nil {
		return Session{}, err
	}
	for _, x := range list {
		if x.ID == name || strings.EqualFold(x.Name, name) {
			return x, nil
		}
	}
	return Session{}, fmt.Errorf("there is no session named %q", name)
}

// Auto returns the auto-saved session for a pair of paths. swapped is set
// when it was saved for the pair the other way round; the caller swaps its
// state back. ok is false when there is none.
func (s *Store) Auto(kind, left, right string) (x Session, swapped, ok bool, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.load()
	if err != nil {
		return Session{}, false, false, err
	}
	for _, x := range list {
		if x.Name != "" || x.Kind != kind {
			continue
		}
		switch {
		case x.Left == left && x.Right == right:
			return x, false, true, nil
		case x.Left == right && x.Right == left:
			return x, true, true, nil
		}
	}
	return Session{}, false, false, nil
}

// Swapped reports whether a session is stored for left and right the other
// way round.
func (x Session) Swapped(left, right string) bool {
	return x.Left == right && x.Right == left && left != right
}

// --- writing -----------------------------------------------------------------

// Update changes a session's state: the named session id, or (id "") the
// auto-saved session for kind and the pair, which is created if needed
// (one stored the other way round is replaced). The session's paths become
// left and right; f fills in its state for that orientation. It returns
// the session as stored.
func (s *Store) Update(id, kind, left, right string, f func(*Session)) (Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.load()
	if err != nil {
		return Session{}, err
	}
	now := time.Now()
	i := -1
	for k, x := range list {
		if id != "" && x.ID == id {
			i = k
			break
		}
		if id == "" && x.Name == "" && x.Kind == kind &&
			((x.Left == left && x.Right == right) || (x.Left == right && x.Right == left)) {
			i = k
			break
		}
	}
	var x Session
	switch {
	case i >= 0:
		x = list[i]
	case id != "":
		return Session{}, ErrNotFound
	default:
		x = Session{ID: newID(), Kind: kind, Created: now}
	}
	x.Left, x.Right, x.Modified = left, right, now
	f(&x)
	if i >= 0 {
		list[i] = x
	} else {
		list = append(list, x)
	}
	return x, s.save(capAuto(list))
}

// capAuto drops the least recently used auto-saved sessions beyond MaxAuto.
func capAuto(list []Session) []Session {
	var autos []Session
	for _, x := range list {
		if x.Name == "" {
			autos = append(autos, x)
		}
	}
	if len(autos) <= MaxAuto {
		return list
	}
	slices.SortStableFunc(autos, func(a, b Session) int { return b.Modified.Compare(a.Modified) })
	drop := map[string]bool{}
	for _, x := range autos[MaxAuto:] {
		drop[x.ID] = true
	}
	return slices.DeleteFunc(list, func(x Session) bool { return drop[x.ID] })
}

func newID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("t%x", time.Now().UnixNano())
	}
	return hex.EncodeToString(b[:])
}

// checkName validates a session name, which must be unique (ignoring case)
// among named sessions other than except.
func checkName(list []Session, name, except string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", errors.New("give the session a name")
	}
	for _, x := range list {
		if x.Name != "" && x.ID != except && strings.EqualFold(x.Name, name) {
			return "", fmt.Errorf("there is already a session named %q", x.Name)
		}
	}
	return name, nil
}

// SaveAs stores a copy of a session (named or auto-saved, by ID) as a new
// named session.
func (s *Store) SaveAs(fromID, name, group string) (Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.load()
	if err != nil {
		return Session{}, err
	}
	name, err = checkName(list, name, "")
	if err != nil {
		return Session{}, err
	}
	i := slices.IndexFunc(list, func(x Session) bool { return x.ID == fromID })
	if i < 0 {
		return Session{}, ErrNotFound
	}
	now := time.Now()
	x := clone(list[i])
	x.ID, x.Name, x.Group, x.Created, x.Modified = newID(), name, strings.TrimSpace(group), now, now
	list = append(list, x)
	return x, s.save(list)
}

// Create stores a new named session for a pair with no state yet.
func (s *Store) Create(kind, left, right, name, group string) (Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.load()
	if err != nil {
		return Session{}, err
	}
	name, err = checkName(list, name, "")
	if err != nil {
		return Session{}, err
	}
	now := time.Now()
	x := Session{ID: newID(), Name: name, Group: strings.TrimSpace(group), Kind: kind, Left: left, Right: right, Created: now, Modified: now}
	list = append(list, x)
	return x, s.save(list)
}

// clone deep-copies a session through JSON (its state is plain data).
func clone(x Session) Session {
	b, _ := json.Marshal(x)
	var out Session
	_ = json.Unmarshal(b, &out)
	return out
}

// Rename changes a named session's name and group.
func (s *Store) Rename(id, name, group string) (Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.load()
	if err != nil {
		return Session{}, err
	}
	i := slices.IndexFunc(list, func(x Session) bool { return x.ID == id && x.Name != "" })
	if i < 0 {
		return Session{}, ErrNotFound
	}
	name, err = checkName(list, name, id)
	if err != nil {
		return Session{}, err
	}
	list[i].Name, list[i].Group, list[i].Modified = name, strings.TrimSpace(group), time.Now()
	return list[i], s.save(list)
}

// Delete removes a session.
func (s *Store) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	list, err := s.load()
	if err != nil {
		return err
	}
	n := len(list)
	list = slices.DeleteFunc(list, func(x Session) bool { return x.ID == id })
	if len(list) == n {
		return ErrNotFound
	}
	return s.save(list)
}

// --- compatibility with the per-pair API (Phases 4–7) ------------------------

// Load returns the auto-saved text state for a pair of files as
// Constraints. swapped is set when it was stored the other way round.
func (s *Store) Load(left, right string) (c Constraints, swapped bool, err error) {
	x, swapped, ok, err := s.Auto(Text, left, right)
	if err != nil || !ok || x.Text == nil {
		return Constraints{}, false, err
	}
	return x.Text.Constraints, swapped, nil
}

// Save stores a pair's constraints in its auto-saved session, keeping the
// session's other state.
func (s *Store) Save(left, right string, c Constraints) error {
	_, err := s.Update("", Text, left, right, func(x *Session) {
		if x.Text == nil {
			x.Text = &TextState{}
		}
		x.Text.Constraints = c
	})
	return err
}

// writeFile saves v as JSON atomically (temporary file, then rename).
func (s *Store) writeFile(name string, v any) error {
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(s.dir, name+".*.tmp")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(append(b, '\n')); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(s.dir, name))
}
