//go:build linux

package fsx

import (
	"os"
	"path/filepath"
)

// systemTrash uses the home trash ($XDG_DATA_HOME/Trash). Items on other
// file systems report ErrNoTrash.
func systemTrash(p string) error {
	dir := os.Getenv("XDG_DATA_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return ErrNoTrash
		}
		dir = filepath.Join(home, ".local", "share")
	}
	return xdgTrash(filepath.Join(dir, "Trash"), p)
}
