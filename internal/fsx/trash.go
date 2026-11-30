package fsx

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// ErrNoTrash means the system trash can't be used for a path (not
// supported on this system, or the item is on another drive than the
// trash).
var ErrNoTrash = errors.New("can't move this item to the trash")

// trash is replaced in tests.
var trash = systemTrash

// Trash moves the file or folder at p to the system trash.
func Trash(p string) error {
	abs, err := filepath.Abs(p)
	if err != nil {
		return err
	}
	if _, err := os.Lstat(abs); err != nil {
		return err
	}
	return trash(abs)
}

// xdgTrash moves p into a freedesktop.org trash folder (Linux and other
// Unix desktops): the item goes to <trashDir>/files and a .trashinfo
// record to <trashDir>/info, so file managers can restore it.
func xdgTrash(trashDir, p string) error {
	files := filepath.Join(trashDir, "files")
	info := filepath.Join(trashDir, "info")
	if err := os.MkdirAll(files, 0o700); err != nil {
		return err
	}
	if err := os.MkdirAll(info, 0o700); err != nil {
		return err
	}
	base := filepath.Base(p)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	for i := 1; i < 10000; i++ {
		name := base
		if i > 1 {
			name = stem + "." + strconv.Itoa(i) + ext
		}
		rec, err := os.OpenFile(filepath.Join(info, name+".trashinfo"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return err
		}
		u := (&url.URL{Path: p}).EscapedPath()
		_, werr := fmt.Fprintf(rec, "[Trash Info]\nPath=%s\nDeletionDate=%s\n", u, time.Now().Format("2006-01-02T15:04:05"))
		cerr := rec.Close()
		if werr == nil {
			werr = cerr
		}
		if werr == nil {
			werr = os.Rename(p, filepath.Join(files, name))
		}
		if werr != nil {
			_ = os.Remove(filepath.Join(info, name+".trashinfo"))
			if isCrossDevice(werr) {
				return ErrNoTrash
			}
			return werr
		}
		return nil
	}
	return errors.New("the trash has too many items with this name")
}

func isCrossDevice(err error) bool {
	var le *os.LinkError
	return errors.As(err, &le) && strings.Contains(le.Err.Error(), "cross-device")
}
