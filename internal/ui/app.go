// Package ui is the Go side of the desktop app. Wails binds every exported
// method of App so the frontend can call it as window.go.ui.App.<Method>,
// which returns a Promise.
//
// Everything except the native dialogs is plain Go and tested without a
// window; see view.go for the comparison view model.
package ui

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"compare/internal/fsx"
	"compare/internal/rules"
	"compare/internal/session"
	"compare/internal/settings"
	"compare/internal/table"
	"compare/internal/watch"
)

// App is bound to the frontend.
type App struct {
	ctx     context.Context
	store   *settings.Store
	args    []string // paths given on the command line
	version string
	// warning is shown once at startup, e.g. for an unreadable settings file.
	warning string
	// sessionArg is a session name from the command line (--session).
	sessionArg string

	// Open text comparisons, by TextView.ID (see compare.go).
	mu       sync.Mutex
	compares map[int]*textCompare
	folders  map[int]*folderCompare // see folder.go
	nextID   int                    // shared by text and folder comparisons
	watcher  *watch.Watcher         // started on first use; nil if unavailable
	// emit sends an event to the frontend; replaced in tests.
	emit func(name string, data any)
	// sessions remembers each file pair's alignments and isolations.
	sessions *session.Store
}

// New returns the app for the given settings store and command-line paths
// (zero, one or two).
func New(store *settings.Store, args []string, version string) *App {
	a := &App{store: store, args: args, version: version, compares: map[int]*textCompare{}, folders: map[int]*folderCompare{}, sessions: session.Open(store.Dir())}
	a.emit = func(name string, data any) {
		if a.ctx != nil {
			runtime.EventsEmit(a.ctx, name, data)
		}
	}
	return a
}

// OnStartup returns the Wails startup hook for a. It's a function rather
// than a method so Wails doesn't expose it to the frontend.
func OnStartup(a *App) func(context.Context) {
	return func(ctx context.Context) { a.ctx = ctx }
}

// OnBeforeClose returns the Wails hook that runs when the window is about
// to close: with unsaved edits it asks first, and returns true to keep the
// window open.
func OnBeforeClose(a *App) func(context.Context) bool {
	return func(ctx context.Context) bool {
		n := a.unsaved()
		if n == 0 {
			return false
		}
		msg := "A file has unsaved changes."
		if n > 1 {
			msg = fmt.Sprintf("%d files have unsaved changes.", n)
		}
		choice, err := runtime.MessageDialog(ctx, runtime.MessageDialogOptions{
			Type:          runtime.QuestionDialog,
			Title:         "Quit without saving?",
			Message:       msg + " If you quit now, the changes are lost.",
			Buttons:       []string{"Quit", "Cancel"},
			DefaultButton: "Cancel",
			CancelButton:  "Cancel",
		})
		return err != nil || choice != "Quit"
	}
}

// OnShutdown returns the Wails hook that stops file watching.
func OnShutdown(a *App) func(context.Context) {
	return func(context.Context) { a.shutdown() }
}

// SetSession records a session to open at startup (by name or ID).
func (a *App) SetSession(name string) { a.sessionArg = name }

// SetWarning records a message to show once at startup.
func (a *App) SetWarning(msg string) { a.warning = msg }

// TabSpec describes a tab to open.
type TabSpec struct {
	Kind  settings.Kind `json:"kind"`
	Left  string        `json:"left"`
	Right string        `json:"right"`
	// Session is a named session's ID, and Title its name.
	Session string `json:"session,omitempty"`
	Title   string `json:"title,omitempty"`
}

// InitialState is what the frontend shows at launch.
type InitialState struct {
	// Tabs to open from the command line (at most one for now).
	Tabs []TabSpec `json:"tabs"`
	// HomeLeft pre-fills the home screen's left path (one argument given).
	HomeLeft string `json:"homeLeft"`
	// Warning is a message to show, e.g. a bad command-line path.
	Warning string `json:"warning"`
	Version string `json:"version"`
}

// Initial returns the launch state from the command-line paths. The
// frontend calls it once when it starts, so comparisons still registered
// from an earlier page load (a reload in "wails dev") are forgotten: their
// tabs are gone, and their unsaved edits shouldn't block quitting.
func (a *App) Initial() InitialState {
	a.closeAll()
	a.closeFolders()
	st := InitialState{Warning: a.warning, Version: a.version}
	if a.sessionArg != "" {
		x, err := a.sessions.FindName(a.sessionArg)
		if err != nil {
			st.Warning = join(st.Warning, err.Error())
		} else {
			st.Tabs = append(st.Tabs, *sessionTab(x))
		}
		return st
	}
	switch len(a.args) {
	case 0:
	case 1:
		st.HomeLeft = absPath(a.args[0])
	case 2:
		left, right := absPath(a.args[0]), absPath(a.args[1])
		kind, err := a.Classify(left, right)
		if err != nil {
			st.Warning = join(st.Warning, err.Error())
			break
		}
		st.Tabs = []TabSpec{{Kind: kind, Left: left, Right: right}}
	default:
		st.Warning = join(st.Warning, fmt.Sprintf("expected at most two paths, got %d", len(a.args)))
	}
	return st
}

func join(a, b string) string {
	if a == "" {
		return b
	}
	return a + "\n" + b
}

func absPath(p string) string {
	if abs, err := filepath.Abs(p); err == nil {
		return abs
	}
	return p
}

// Classify reports whether two paths make a text (file) or folder
// comparison: both must exist and be the same kind.
func (a *App) Classify(left, right string) (settings.Kind, error) {
	if left == "" || right == "" {
		return "", errors.New("choose both a left and a right path")
	}
	li, err := os.Stat(left)
	if err != nil {
		return "", describe("left", left, err)
	}
	ri, err := os.Stat(right)
	if err != nil {
		return "", describe("right", right, err)
	}
	// Archives (zip, tar) open as folders, against a folder or another
	// archive.
	ldir := li.IsDir() || fsx.IsArchive(left)
	rdir := ri.IsDir() || fsx.IsArchive(right)
	switch {
	case ldir && rdir:
		return settings.Folder, nil
	case !li.IsDir() && !ri.IsDir():
		if table.IsTable(left) && table.IsTable(right) {
			return settings.Table, nil
		}
		return settings.Text, nil
	}
	return "", errors.New("can't compare a file with a folder")
}

// describe turns a file error into a message for people: "left: /x/y.txt
// doesn't exist" rather than "stat /x/y.txt: no such file or directory".
func describe(side, path string, err error) error {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("%s: %s doesn't exist", side, path)
	case errors.Is(err, fs.ErrPermission):
		return fmt.Errorf("%s: no permission to read %s", side, path)
	}
	return fmt.Errorf("%s: %w", side, err)
}

func (a *App) addRecent(kind settings.Kind, left, right string) {
	// Failing to save history shouldn't fail the comparison.
	_ = a.store.AddRecent(settings.Recent{Kind: kind, Left: left, Right: right, When: time.Now()})
}

// Settings returns the current settings.
func (a *App) Settings() settings.Settings {
	st, _ := a.store.Settings()
	return st
}

// SaveSettings saves the settings and returns them as stored (invalid
// values are replaced with defaults).
func (a *App) SaveSettings(st settings.Settings) (settings.Settings, error) {
	return a.store.SaveSettings(st)
}

// DefaultFileTypes returns the built-in file types (Settings' "Reset").
func (a *App) DefaultFileTypes() []rules.FileType { return rules.BuiltinTypes() }

// Recent returns the recent comparisons, newest first.
func (a *App) Recent() []settings.Recent {
	list, _ := a.store.Recent()
	if list == nil {
		list = []settings.Recent{}
	}
	return list
}

// RemoveRecent deletes one recent entry.
func (a *App) RemoveRecent(kind settings.Kind, left, right string) error {
	return a.store.RemoveRecent(kind, left, right)
}

// ClearRecent empties the recent list.
func (a *App) ClearRecent() error {
	return a.store.ClearRecent()
}

// BrowseFile shows the native open-file dialog. It returns "" if the user
// cancels.
func (a *App) BrowseFile(title, start string) (string, error) {
	return runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{Title: title, DefaultDirectory: startDir(start)})
}

// BrowseFolder shows the native choose-folder dialog. It returns "" if the
// user cancels.
func (a *App) BrowseFolder(title, start string) (string, error) {
	return runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{Title: title, DefaultDirectory: startDir(start)})
}

// startDir picks the dialog's starting folder from a path the user already
// typed: the folder itself, or the folder containing the file.
func startDir(p string) string {
	if p == "" {
		return ""
	}
	if fi, err := os.Stat(p); err == nil && fi.IsDir() {
		return p
	}
	if fi, err := os.Stat(filepath.Dir(p)); err == nil && fi.IsDir() {
		return filepath.Dir(p)
	}
	return ""
}

// BrowseSave shows the native save dialog, starting at the file start. It
// returns "" if the user cancels.
func (a *App) BrowseSave(title, start string) (string, error) {
	return runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:            title,
		DefaultDirectory: startDir(start),
		DefaultFilename:  filepath.Base(start),
	})
}
