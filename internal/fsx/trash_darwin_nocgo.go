//go:build darwin && !cgo

package fsx

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// systemTrash moves p into ~/.Trash. Without cgo there's no Finder API, so
// "Put Back" isn't available; items on other volumes can't be trashed.
func systemTrash(p string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return ErrNoTrash
	}
	dir := filepath.Join(home, ".Trash")
	base := filepath.Base(p)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	for i := 1; i < 10000; i++ {
		name := base
		if i > 1 {
			name = stem + " " + strconv.Itoa(i) + ext
		}
		dst := filepath.Join(dir, name)
		if _, err := os.Lstat(dst); err == nil {
			continue
		}
		err := os.Rename(p, dst)
		if isCrossDevice(err) {
			return ErrNoTrash
		}
		return err
	}
	return ErrNoTrash
}
