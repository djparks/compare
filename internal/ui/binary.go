package ui

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"time"
)

// maxBinaryView is how much of each file the hex view gets. Beyond it the
// files are still compared for "identical", but not shown.
const maxBinaryView = 16 << 20

// maxBinaryRanges caps the differing runs sent for navigation.
const maxBinaryRanges = 100000

// BinaryView is the payload for the hex view: both files' bytes (base64 in
// JSON) and where they differ. Bytes are compared at the same offset; an
// inserted byte shifts everything after it (no realignment).
type BinaryView struct {
	Left      FileInfo `json:"left"`
	Right     FileInfo `json:"right"`
	LeftData  []byte   `json:"leftData"`
	RightData []byte   `json:"rightData"`
	// Truncated is set when a file is larger than what was sent.
	Truncated bool `json:"truncated"`
	Identical bool `json:"identical"`
	// DiffBytes counts differing bytes in the part both files share, plus
	// the difference in length.
	DiffBytes int64 `json:"diffBytes"`
	// Ranges are runs of differing offsets [start, end) within the bytes
	// sent (the tail of the longer file is one run).
	Ranges [][2]int64 `json:"ranges"`
}

// BinaryCompare compares two files byte by byte for the hex view.
func (a *App) BinaryCompare(left, right string) (*BinaryView, error) {
	var v BinaryView
	var sizes [2]int64
	for i, p := range [2]string{left, right} {
		fi, err := os.Stat(p)
		if err != nil {
			return nil, describe(sideNames[i], p, err)
		}
		f, err := os.Open(p)
		if err != nil {
			return nil, describe(sideNames[i], p, err)
		}
		data, err := io.ReadAll(io.LimitReader(f, maxBinaryView))
		f.Close()
		if err != nil {
			return nil, describe(sideNames[i], p, err)
		}
		info := FileInfo{Path: p, Name: filepath.Base(p), Size: fi.Size(), ModTime: fi.ModTime().Format(time.RFC3339), Binary: true}
		sizes[i] = fi.Size()
		if i == 0 {
			v.Left, v.LeftData = info, data
		} else {
			v.Right, v.RightData = info, data
		}
	}
	v.Truncated = sizes[0] > maxBinaryView || sizes[1] > maxBinaryView
	v.Ranges = binaryRanges(v.LeftData, v.RightData)
	for _, r := range v.Ranges {
		v.DiffBytes += r[1] - r[0]
	}
	if v.Truncated {
		v.DiffBytes += abs(sizes[0]-sizes[1]) - abs(int64(len(v.LeftData)-len(v.RightData)))
		v.Identical = sizes[0] == sizes[1] && len(v.Ranges) == 0 && sameFiles(left, right)
	} else {
		v.Identical = len(v.Ranges) == 0
	}
	return &v, nil
}

func abs(n int64) int64 {
	if n < 0 {
		return -n
	}
	return n
}

// binaryRanges finds the runs of offsets where a and b differ; the tail of
// the longer one counts as different.
func binaryRanges(a, b []byte) [][2]int64 {
	out := [][2]int64{}
	n := min(len(a), len(b))
	for i := 0; i < n; {
		if a[i] == b[i] {
			// Skip equal stretches quickly.
			j := i + 1
			for j < n && a[j] == b[j] {
				j++
			}
			i = j
			continue
		}
		j := i + 1
		for j < n && a[j] != b[j] {
			j++
		}
		out = append(out, [2]int64{int64(i), int64(j)})
		if len(out) >= maxBinaryRanges {
			return out
		}
		i = j
	}
	if len(a) != len(b) {
		out = append(out, [2]int64{int64(n), int64(max(len(a), len(b)))})
	}
	return out
}

// sameFiles compares two whole files of the same size.
func sameFiles(a, b string) bool {
	fa, err := os.Open(a)
	if err != nil {
		return false
	}
	defer fa.Close()
	fb, err := os.Open(b)
	if err != nil {
		return false
	}
	defer fb.Close()
	ba, bb := make([]byte, 1<<20), make([]byte, 1<<20)
	for {
		na, ea := io.ReadFull(fa, ba)
		nb, eb := io.ReadFull(fb, bb)
		if na != nb || !bytes.Equal(ba[:na], bb[:nb]) {
			return false
		}
		if ea != nil || eb != nil {
			return (ea == io.EOF || ea == io.ErrUnexpectedEOF) && (eb == io.EOF || eb == io.ErrUnexpectedEOF)
		}
	}
}
