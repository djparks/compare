// Package settings stores application settings and the list of recent
// comparisons as JSON files in the user's config directory
// (os.UserConfigDir()/gocompare).
//
// Settings are separate from sessions (Plan.md Phase 8): they're the
// defaults for every new comparison, while a session will remember one
// comparison's own paths, options and alignments.
package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"compare/internal/convert"
	"compare/internal/fsx"
	"compare/internal/rules"
)

// Version is the current settings schema version. Bump it when a change
// needs migrating, and handle the old version in migrate.
const Version = 1

// Settings are the user's preferences.
type Settings struct {
	Version int `json:"version"`

	// Theme is "system", "light" or "dark".
	Theme string `json:"theme"`
	// FontFamily is a CSS font-family list for the text panes; empty means
	// the platform's monospace font.
	FontFamily string `json:"fontFamily"`
	// UIFontFamily and UIFontSize set the interface font ("" and 0: the
	// system font at 13 px).
	UIFontFamily string `json:"uiFontFamily"`
	UIFontSize   int    `json:"uiFontSize"`
	// Syntax turns on syntax highlighting in the text panes.
	Syntax bool `json:"syntax"`
	// Palette is "default" or "colorblind" (difference colours that don't
	// rely on telling red from green).
	Palette string `json:"palette"`
	// Keymap is the keyboard shortcut preset and the user's changes.
	Keymap   Keymap `json:"keymap"`
	FontSize int    `json:"fontSize"`
	TabWidth int    `json:"tabWidth"`

	// Compare holds the default compare options for new comparisons.
	Compare rules.Options `json:"compare"`
	// Algorithm is "histogram" (default; more readable, faster on big
	// files) or "myers" (minimal, like diff).
	Algorithm string `json:"algorithm"`
	// Intraline is "word", "char" or "none".
	Intraline string `json:"intraline"`
	// Fallback is the encoding for files that aren't UTF-8 or UTF-16.
	Fallback string `json:"fallbackEncoding"`

	// View options for text comparisons (toolbar toggles).
	WordWrap       bool `json:"wordWrap"`
	ShowWhitespace bool `json:"showWhitespace"`
	LineDetails    bool `json:"lineDetails"`
	// ContextLines is how many unchanged lines the "Context" filter shows
	// around each difference.
	ContextLines int `json:"contextLines"`

	// FileTypes are rule sets by file name (first match wins); files that
	// match none use the compare options above ("Everything Else").
	FileTypes []rules.FileType `json:"fileTypes"`
	// IgnorePatterns are regular expressions removed from every line
	// before comparing, so differences in them are unimportant.
	IgnorePatterns []string `json:"ignorePatterns"`
	// DetectMoves marks blocks of lines that moved elsewhere.
	DetectMoves bool `json:"detectMoves"`
	// Converters turn matching files into text before comparing.
	Converters []convert.Converter `json:"converters"`

	// Folder holds the default options for folder comparisons (Align With
	// pairs belong to each comparison, not here).
	Folder fsx.Options `json:"folder"`
	// Sync holds the default folder sync choices.
	Sync SyncDefaults `json:"sync"`
}

// Keymap is a shortcut preset ("default" or "bc") plus overrides: command
// id → shortcuts (an empty list unbinds the command).
type Keymap struct {
	Preset string              `json:"preset"`
	Custom map[string][]string `json:"custom"`
}

// SyncDefaults are the default folder sync choices.
type SyncDefaults struct {
	Mode string `json:"mode"`
	fsx.SyncOptions
	fsx.ApplyOptions
}

// Defaults returns the settings used when none are saved.
func Defaults() Settings {
	return Settings{
		Version:   Version,
		Theme:     "system",
		FontSize:  13,
		TabWidth:  4,
		Algorithm: "histogram",
		Intraline: "word",
		Fallback:  "Windows-1252",

		LineDetails:  true,
		ContextLines: 3,

		Syntax:  true,
		Palette: "default",
		Keymap:  Keymap{Preset: "default", Custom: map[string][]string{}},

		FileTypes:      rules.BuiltinTypes(),
		IgnorePatterns: []string{},
		DetectMoves:    true,
		Converters:     []convert.Converter{},

		Folder: fsx.DefaultOptions(),
		Sync: SyncDefaults{
			Mode:         string(fsx.UpdateRight),
			ApplyOptions: fsx.ApplyOptions{Trash: true, PreserveTimes: true},
		},
	}
}

// normalize replaces missing or invalid values with defaults, so a
// hand-edited or older file can't put the app in a bad state.
func (s *Settings) normalize() {
	d := Defaults()
	if !slices.Contains([]string{"system", "light", "dark"}, s.Theme) {
		s.Theme = d.Theme
	}
	if s.FontSize < 6 || s.FontSize > 72 {
		s.FontSize = d.FontSize
	}
	if s.TabWidth < 1 || s.TabWidth > 16 {
		s.TabWidth = d.TabWidth
	}
	if !slices.Contains([]string{"histogram", "myers"}, s.Algorithm) {
		s.Algorithm = d.Algorithm
	}
	if !slices.Contains([]string{"word", "char", "none"}, s.Intraline) {
		s.Intraline = d.Intraline
	}
	if !slices.Contains([]string{"Windows-1252", "ISO-8859-1"}, s.Fallback) {
		s.Fallback = d.Fallback
	}
	if s.ContextLines < 0 || s.ContextLines > 99 {
		s.ContextLines = d.ContextLines
	}
	if !slices.Contains([]string{"default", "colorblind"}, s.Palette) {
		s.Palette = d.Palette
	}
	if s.UIFontSize != 0 && (s.UIFontSize < 9 || s.UIFontSize > 24) {
		s.UIFontSize = 0
	}
	if !slices.Contains([]string{"default", "bc"}, s.Keymap.Preset) {
		s.Keymap.Preset = d.Keymap.Preset
	}
	if s.Keymap.Custom == nil {
		s.Keymap.Custom = map[string][]string{}
	}
	if s.FileTypes == nil {
		s.FileTypes = d.FileTypes
	}
	for i := range s.FileTypes {
		ft := &s.FileTypes[i]
		if !rules.ValidGrammar(ft.Grammar) {
			ft.Grammar = ""
		}
		if ft.TabWidth < 0 || ft.TabWidth > 16 {
			ft.TabWidth = 0
		}
		if ft.Encoding != "" && !slices.Contains([]string{"UTF-8", "UTF-16LE", "UTF-16BE", "Windows-1252", "ISO-8859-1"}, ft.Encoding) {
			ft.Encoding = ""
		}
		if ft.Patterns == nil {
			ft.Patterns = []string{}
		}
	}
	if s.IgnorePatterns == nil {
		s.IgnorePatterns = []string{}
	}
	if s.Converters == nil {
		s.Converters = []convert.Converter{}
	}
	if s.Folder.Method == "" {
		s.Folder = d.Folder // not set (an older file, or a zero value)
	}
	s.Folder.Normalize()
	s.Folder.Align = []fsx.Pair{}
	if s.Sync.Mode == "" {
		s.Sync = d.Sync
	}
	if _, err := fsx.ParseSyncMode(s.Sync.Mode); err != nil {
		s.Sync.Mode = d.Sync.Mode
	}
	s.Version = Version
}

// Kind is the type of a comparison.
type Kind string

const (
	Text   Kind = "text"
	Folder Kind = "folder"
	// Sync is a folder sync (a folder comparison with sync actions).
	Sync Kind = "sync"
	// Table is a table (CSV/TSV) comparison.
	Table Kind = "table"
)

// Recent is one entry in the recent-comparisons list.
type Recent struct {
	Kind  Kind      `json:"kind"`
	Left  string    `json:"left"`
	Right string    `json:"right"`
	When  time.Time `json:"when"`
}

// MaxRecent is how many recent comparisons are kept.
const MaxRecent = 25

// Store reads and writes the files in one directory. It is safe for
// concurrent use.
type Store struct {
	dir string
	mu  sync.Mutex
}

// Open returns a store for dir, which is created on first save. Use
// DefaultDir for the standard location.
func Open(dir string) *Store {
	return &Store{dir: dir}
}

// Dir is the folder the store keeps its files in.
func (s *Store) Dir() string { return s.dir }

// DefaultDir is os.UserConfigDir()/gocompare.
func DefaultDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "gocompare"), nil
}

const (
	settingsFile = "settings.json"
	recentFile   = "recent.json"
)

// Settings returns the saved settings, or the defaults if none are saved.
// A file that can't be parsed is reported as an error alongside the
// defaults, so the caller can warn and carry on.
func (s *Store) Settings() (Settings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := Defaults()
	err := s.read(settingsFile, &st)
	if err != nil {
		st = Defaults()
	}
	st.normalize()
	return st, err
}

// SaveSettings validates and writes st, returning the normalized settings
// as saved. Invalid ignore patterns are an error (nothing is saved).
func (s *Store) SaveSettings(st Settings) (Settings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st.normalize()
	if _, err := rules.CompilePatterns(st.IgnorePatterns); err != nil {
		return st, err
	}
	return st, s.write(settingsFile, st)
}

// Recent returns the recent comparisons, newest first.
func (s *Store) Recent() ([]Recent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var list []Recent
	if err := s.read(recentFile, &list); err != nil {
		return nil, err
	}
	return list, nil
}

// AddRecent records a comparison as the newest entry, removing an older
// entry for the same paths and trimming the list to MaxRecent.
func (s *Store) AddRecent(r Recent) error {
	return s.updateRecent(func(list []Recent) []Recent {
		list = slices.DeleteFunc(list, func(e Recent) bool {
			return e.Kind == r.Kind && e.Left == r.Left && e.Right == r.Right
		})
		list = append([]Recent{r}, list...)
		return list[:min(len(list), MaxRecent)]
	})
}

// RemoveRecent deletes the entry for these paths, if present.
func (s *Store) RemoveRecent(kind Kind, left, right string) error {
	return s.updateRecent(func(list []Recent) []Recent {
		return slices.DeleteFunc(list, func(e Recent) bool {
			return e.Kind == kind && e.Left == left && e.Right == right
		})
	})
}

// ClearRecent empties the list.
func (s *Store) ClearRecent() error {
	return s.updateRecent(func([]Recent) []Recent { return []Recent{} })
}

func (s *Store) updateRecent(f func([]Recent) []Recent) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var list []Recent
	// A corrupt recent file isn't worth failing over: start a new list.
	_ = s.read(recentFile, &list)
	return s.write(recentFile, f(list))
}

// read decodes a JSON file into v. A missing file leaves v unchanged and is
// not an error.
func (s *Store) read(name string, v any) error {
	data, err := os.ReadFile(filepath.Join(s.dir, name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("settings: %s: %w", name, err)
	}
	return nil
}

// write saves v atomically: to a temporary file in the same directory, then
// renamed over the old one, so a crash never leaves a half-written file.
func (s *Store) write(name string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(s.dir, name+".*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // no-op after a successful rename
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(s.dir, name))
}
