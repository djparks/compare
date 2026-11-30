// Package watch reports changes to individual files on disk.
//
// It watches each file's folder rather than the file itself. Many editors
// save by writing a temporary file and renaming it over the original; a
// watch on the file would follow the old, now unlinked, inode and miss
// every later change. A folder watch sees the rename and keeps working.
//
// Events for one file are debounced: a save that arrives as several events
// (create, write, chmod, rename) produces one callback.
package watch

import (
	"path/filepath"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
)

// Watcher watches files. The zero value is not usable; call New.
type Watcher struct {
	w     *fsnotify.Watcher
	delay time.Duration

	mu     sync.Mutex
	dirs   map[string]int // folder → number of watched files in it
	subs   map[string]map[int]func()
	timers map[string]*time.Timer
	next   int
	closed bool
}

// New starts a watcher whose callbacks run delay after the last event for a
// file.
func New(delay time.Duration) (*Watcher, error) {
	fw, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	w := &Watcher{
		w:      fw,
		delay:  delay,
		dirs:   map[string]int{},
		subs:   map[string]map[int]func(){},
		timers: map[string]*time.Timer{},
	}
	go w.loop()
	return w, nil
}

// Key is the path a watch applies to: absolute, cleaned, with symlinks
// resolved, so a change to a link's target is reported for the link.
func Key(path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	return filepath.Clean(path)
}

// Watch calls fn (on its own goroutine) whenever the file at path is
// created, written, renamed or removed. The returned function stops it.
func (w *Watcher) Watch(path string, fn func()) (stop func(), err error) {
	key := Key(path)
	dir := filepath.Dir(key)
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.dirs[dir] == 0 {
		if err := w.w.Add(dir); err != nil {
			return nil, err
		}
	}
	w.dirs[dir]++
	if w.subs[key] == nil {
		w.subs[key] = map[int]func(){}
	}
	id := w.next
	w.next++
	w.subs[key][id] = fn

	var once sync.Once
	return func() { once.Do(func() { w.unwatch(key, dir, id) }) }, nil
}

func (w *Watcher) unwatch(key, dir string, id int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	delete(w.subs[key], id)
	if len(w.subs[key]) == 0 {
		delete(w.subs, key)
		if t := w.timers[key]; t != nil {
			t.Stop()
			delete(w.timers, key)
		}
	}
	if w.dirs[dir]--; w.dirs[dir] <= 0 {
		delete(w.dirs, dir)
		if !w.closed {
			_ = w.w.Remove(dir)
		}
	}
}

// Close stops the watcher. Pending callbacks are dropped.
func (w *Watcher) Close() error {
	w.mu.Lock()
	w.closed = true
	for _, t := range w.timers {
		t.Stop()
	}
	w.timers = map[string]*time.Timer{}
	w.mu.Unlock()
	return w.w.Close()
}

func (w *Watcher) loop() {
	for {
		select {
		case ev, ok := <-w.w.Events:
			if !ok {
				return
			}
			w.event(filepath.Clean(ev.Name))
		case _, ok := <-w.w.Errors:
			// Overflows and similar errors can't be attributed to a file;
			// there's nothing useful to report.
			if !ok {
				return
			}
		}
	}
}

func (w *Watcher) event(key string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed || len(w.subs[key]) == 0 {
		return
	}
	if t := w.timers[key]; t != nil {
		t.Reset(w.delay)
		return
	}
	w.timers[key] = time.AfterFunc(w.delay, func() {
		w.mu.Lock()
		delete(w.timers, key)
		fns := make([]func(), 0, len(w.subs[key]))
		for _, fn := range w.subs[key] {
			fns = append(fns, fn)
		}
		w.mu.Unlock()
		for _, fn := range fns {
			fn()
		}
	})
}
