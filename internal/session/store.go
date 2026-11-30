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
	b, err := os.ReadFile(filepath.Join(s.dir, constraintsFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var f file
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, err
	}
	return f.Pairs, nil
}

func (s *Store) write(pairs []entry) error {
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(file{Version: 1, Pairs: pairs}, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(s.dir, constraintsFile+".*.tmp")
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
	return os.Rename(tmp.Name(), filepath.Join(s.dir, constraintsFile))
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
