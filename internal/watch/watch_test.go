package watch

import (
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

// waitFor polls until cond is true or a generous timeout passes (file
// events are asynchronous and CI machines are slow).
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestWatch(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "f.txt")
	other := filepath.Join(dir, "other.txt")
	os.WriteFile(p, []byte("1"), 0o644)
	os.WriteFile(other, []byte("1"), 0o644)

	w, err := New(50 * time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	var n atomic.Int32
	stop, err := w.Watch(p, func() { n.Add(1) })
	if err != nil {
		t.Fatal(err)
	}

	// An in-place write.
	os.WriteFile(p, []byte("2"), 0o644)
	waitFor(t, "write", func() bool { return n.Load() == 1 })

	// A save by rename (temp file renamed over the original) is still seen,
	// and its several events are debounced into one callback.
	tmp := filepath.Join(dir, ".f.txt.tmp")
	os.WriteFile(tmp, []byte("3"), 0o644)
	if err := os.Rename(tmp, p); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "rename", func() bool { return n.Load() == 2 })
	os.WriteFile(p, []byte("4"), 0o644)
	waitFor(t, "write after rename", func() bool { return n.Load() == 3 })

	// Other files in the folder don't trigger it.
	os.WriteFile(other, []byte("2"), 0o644)
	time.Sleep(200 * time.Millisecond)
	if got := n.Load(); got != 3 {
		t.Errorf("other file triggered the watch: %d calls", got)
	}

	// Removal is reported.
	os.Remove(p)
	waitFor(t, "remove", func() bool { return n.Load() == 4 })

	// After stop, nothing.
	stop()
	stop() // idempotent
	os.WriteFile(p, []byte("5"), 0o644)
	time.Sleep(200 * time.Millisecond)
	if got := n.Load(); got != 4 {
		t.Errorf("stopped watch fired: %d calls", got)
	}
}

func TestTwoWatchersSameFile(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "f.txt")
	os.WriteFile(p, []byte("1"), 0o644)
	w, err := New(20 * time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	var a, b atomic.Int32
	stopA, _ := w.Watch(p, func() { a.Add(1) })
	_, _ = w.Watch(p, func() { b.Add(1) })
	stopA()
	// The folder is still watched for b.
	os.WriteFile(p, []byte("2"), 0o644)
	waitFor(t, "b", func() bool { return b.Load() == 1 })
	if a.Load() != 0 {
		t.Error("stopped watcher a fired")
	}
}
