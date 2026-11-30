package fsx

import (
	"archive/tar"
	"archive/zip"
	"compress/bzip2"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// Archives are compared as folders: extracted to a temporary folder first
// (see ExtractArchive), and kept read-only.

// archiveKind returns "zip", "tar", "tgz", "tbz" or "" for a file name.
func archiveKind(p string) string {
	n := strings.ToLower(filepath.Base(p))
	switch {
	case strings.HasSuffix(n, ".tar.gz"), strings.HasSuffix(n, ".tgz"):
		return "tgz"
	case strings.HasSuffix(n, ".tar.bz2"), strings.HasSuffix(n, ".tbz2"), strings.HasSuffix(n, ".tbz"):
		return "tbz"
	case strings.HasSuffix(n, ".tar"):
		return "tar"
	}
	switch filepath.Ext(n) {
	case ".zip", ".jar", ".war", ".ear", ".apk", ".epub", ".docx", ".xlsx", ".pptx", ".odt", ".ods":
		return "zip"
	}
	return ""
}

// IsArchive reports whether a path names an archive gocompare can open as a
// folder (by its name: zip and its relatives, tar, tar.gz, tar.bz2).
func IsArchive(p string) bool { return archiveKind(p) != "" }

// Limits on what an archive may expand to, so a hostile or broken archive
// can't fill the disk. (Variables so tests can lower them.)
var (
	MaxArchiveFiles       = 200000
	MaxArchiveBytes int64 = 8 << 30
)

// ExtractArchive unpacks an archive into dest (an empty folder), keeping
// modification times so a size-and-time comparison works. Entries that
// would land outside dest, links, and special files are skipped. It stops
// when ctx is cancelled.
func ExtractArchive(ctx context.Context, archive, dest string) error {
	switch archiveKind(archive) {
	case "zip":
		return extractZip(ctx, archive, dest)
	case "tar", "tgz", "tbz":
		return extractTar(ctx, archive, dest)
	}
	return fmt.Errorf("%s isn't an archive gocompare can open", filepath.Base(archive))
}

// target returns where an entry goes, or "" when its name would escape dest
// ("../x", an absolute path, a drive letter).
func target(dest, name string) string {
	name = strings.ReplaceAll(name, `\`, "/")
	if strings.HasPrefix(name, "/") || (len(name) > 1 && name[1] == ':') {
		return ""
	}
	clean := path.Clean(name)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return ""
	}
	return filepath.Join(dest, filepath.FromSlash(clean))
}

type extractor struct {
	ctx   context.Context
	dest  string
	files int
	bytes int64
	// dirs get their times set last (writing files into them changes them).
	dirs []dirTime
}

type dirTime struct {
	path string
	t    time.Time
}

var errTooBig = errors.New("the archive expands to more than gocompare will unpack")

func (x *extractor) file(name string, mode os.FileMode, mod time.Time, size int64, open func() (io.ReadCloser, error)) error {
	if err := x.ctx.Err(); err != nil {
		return err
	}
	p := target(x.dest, name)
	if p == "" {
		return nil
	}
	x.files++
	x.bytes += max(size, 0)
	if x.files > MaxArchiveFiles || x.bytes > MaxArchiveBytes {
		return errTooBig
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	rc, err := open()
	if err != nil {
		return err
	}
	defer rc.Close()
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, mode.Perm()|0o600)
	if err != nil {
		return err
	}
	// Copy at most what's left of the budget, so a lying size field can't
	// write more.
	n, err := io.Copy(f, io.LimitReader(ctxReader{x.ctx, rc}, MaxArchiveBytes-x.bytes+max(size, 0)+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	x.bytes += n - max(size, 0)
	if x.bytes > MaxArchiveBytes {
		return errTooBig
	}
	return os.Chtimes(p, mod, mod)
}

func (x *extractor) dir(name string, mod time.Time) error {
	p := target(x.dest, name)
	if p == "" {
		return nil
	}
	if err := os.MkdirAll(p, 0o755); err != nil {
		return err
	}
	x.dirs = append(x.dirs, dirTime{p, mod})
	return nil
}

func (x *extractor) finish() {
	for i := len(x.dirs) - 1; i >= 0; i-- {
		_ = os.Chtimes(x.dirs[i].path, x.dirs[i].t, x.dirs[i].t)
	}
}

func extractZip(ctx context.Context, archive, dest string) error {
	zr, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer zr.Close()
	x := &extractor{ctx: ctx, dest: dest}
	for _, f := range zr.File {
		mode := f.Mode()
		switch {
		case mode.IsDir() || strings.HasSuffix(f.Name, "/"):
			err = x.dir(f.Name, f.Modified)
		case mode.IsRegular():
			err = x.file(f.Name, mode, f.Modified, int64(f.UncompressedSize64), f.Open)
		default:
			continue // links, devices
		}
		if err != nil {
			return err
		}
	}
	x.finish()
	return nil
}

func extractTar(ctx context.Context, archive, dest string) error {
	fh, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer fh.Close()
	var r io.Reader = fh
	switch archiveKind(archive) {
	case "tgz":
		gz, err := gzip.NewReader(fh)
		if err != nil {
			return err
		}
		defer gz.Close()
		r = gz
	case "tbz":
		r = bzip2.NewReader(fh)
	}
	tr := tar.NewReader(r)
	x := &extractor{ctx: ctx, dest: dest}
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		switch h.Typeflag {
		case tar.TypeDir:
			err = x.dir(h.Name, h.ModTime)
		case tar.TypeReg:
			err = x.file(h.Name, os.FileMode(h.Mode), h.ModTime, h.Size, func() (io.ReadCloser, error) { return io.NopCloser(tr), nil })
		default:
			continue // links, devices, PAX headers
		}
		if err != nil {
			return err
		}
	}
	x.finish()
	return nil
}
