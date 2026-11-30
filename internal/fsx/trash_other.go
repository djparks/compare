//go:build !darwin && !linux

package fsx

// systemTrash isn't implemented here yet (Windows needs the shell's
// IFileOperation); callers offer a permanent delete instead.
func systemTrash(string) error { return ErrNoTrash }
