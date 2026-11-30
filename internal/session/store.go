package session

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// MaxPairs caps how many file pairs the store remembers; the least recently
// used are forgotten first.
const MaxPairs = 200

const constraintsFile = "constraints.json"

// Store keeps each file pair's constraints in constraints.json in a folder
// (the settings folder).
type Store struct {
	dir string
	mu  sync.Mutex
}

// Open returns a store in dir. Nothing is read until it is used.
func Open(dir string) *Store { return &Store{dir: dir} }

type entry struct {
	Left        string      `json:"left"`
	Right       string      `json:"right"`
	Used        time.Time   `json:"used"`
	Constraints Constraints `json:"constraints"`
}

type file struct {
	Version int     `json:"version"`
	Pairs   []entry `json:"pairs"`
}

func (s *Store) read() ([]entry, error) {
	var f file
	err := s.readFile(constraintsFile, &f)
	return f.Pairs, err
}

func (s *Store) write(pairs []entry) error {
	return s.writeFile(constraintsFile, file{Version: 1, Pairs: pairs})
}

// readFile decodes a JSON file in the store's folder; a missing file leaves
// v unchanged.
func (s *Store) readFile(name string, v any) error {
	b, err := os.ReadFile(filepath.Join(s.dir, name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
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
	if _, err := tmp.Write(b); err != nil {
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

// Load returns the constraints saved for a pair of files. swapped is true
// when they were saved for the pair the other way round (left and right
// swapped); the caller swaps the sides back.
func (s *Store) Load(left, right string) (c Constraints, swapped bool, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	pairs, err := s.read()
	if err != nil {
		return Constraints{}, false, err
	}
	for _, e := range pairs {
		switch {
		case e.Left == left && e.Right == right:
			return e.Constraints, false, nil
		case e.Left == right && e.Right == left:
			return e.Constraints, true, nil
		}
	}
	return Constraints{}, false, nil
}

// Save stores a pair's constraints (empty constraints remove the pair). A
// pair saved the other way round is replaced.
func (s *Store) Save(left, right string, c Constraints) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	pairs, err := s.read()
	if err != nil {
		pairs = nil // an unreadable file is replaced rather than blocking saves
	}
	out := pairs[:0]
	for _, e := range pairs {
		if (e.Left == left && e.Right == right) || (e.Left == right && e.Right == left) {
			continue
		}
		out = append(out, e)
	}
	if !c.IsZero() {
		out = append(out, entry{Left: left, Right: right, Used: time.Now(), Constraints: c})
	}
	if len(out) > MaxPairs {
		sort.SliceStable(out, func(i, j int) bool { return out[i].Used.After(out[j].Used) })
		out = out[:MaxPairs]
	}
	if len(out) == 0 && len(pairs) == 0 {
		return nil // nothing stored, nothing to store
	}
	return s.write(out)
}

const foldersFile = "folders.json"

// FolderPair is a manual pairing in a folder comparison (Align With): a left
// entry with a right one, by paths relative to each root.
type FolderPair struct {
	Left  string `json:"left"`
	Right string `json:"right"`
}

type folderEntry struct {
	Left  string       `json:"left"`
	Right string       `json:"right"`
	Used  time.Time    `json:"used"`
	Pairs []FolderPair `json:"pairs"`
}

type foldersData struct {
	Version int           `json:"version"`
	Folders []folderEntry `json:"folders"`
}

// LoadFolderPairs returns the Align With pairs saved for two folders,
// already swapped back when they were saved the other way round.
func (s *Store) LoadFolderPairs(left, right string) ([]FolderPair, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var d foldersData
	if err := s.readFile(foldersFile, &d); err != nil {
		return nil, err
	}
	for _, e := range d.Folders {
		switch {
		case e.Left == left && e.Right == right:
			return e.Pairs, nil
		case e.Left == right && e.Right == left:
			out := make([]FolderPair, len(e.Pairs))
			for i, p := range e.Pairs {
				out[i] = FolderPair{Left: p.Right, Right: p.Left}
			}
			return out, nil
		}
	}
	return nil, nil
}

// SaveFolderPairs stores two folders' Align With pairs (none removes them).
func (s *Store) SaveFolderPairs(left, right string, pairs []FolderPair) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var d foldersData
	if err := s.readFile(foldersFile, &d); err != nil {
		d = foldersData{} // replace an unreadable file rather than block saves
	}
	had := len(d.Folders)
	out := d.Folders[:0]
	for _, e := range d.Folders {
		if (e.Left == left && e.Right == right) || (e.Left == right && e.Right == left) {
			continue
		}
		out = append(out, e)
	}
	if len(pairs) > 0 {
		out = append(out, folderEntry{Left: left, Right: right, Used: time.Now(), Pairs: pairs})
	}
	if len(out) > MaxPairs {
		sort.SliceStable(out, func(i, j int) bool { return out[i].Used.After(out[j].Used) })
		out = out[:MaxPairs]
	}
	if len(out) == 0 && had == 0 {
		return nil
	}
	return s.writeFile(foldersFile, foldersData{Version: 1, Folders: out})
}
