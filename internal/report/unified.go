// Package report renders comparison results in exportable formats.
package report

import (
	"bufio"
	"fmt"
	"io"
	"time"

	"compare/internal/diff"
)

// Side describes one input of a unified diff.
type Side struct {
	Name         string    // shown in the ---/+++ header
	ModTime      time.Time // zero to omit the timestamp
	Lines        []string
	FinalNewline bool
}

// timeLayout matches GNU diff -u headers.
const timeLayout = "2006-01-02 15:04:05.000000000 -0700"

// WriteUnified writes ops as a unified diff with the given number of context
// lines. It writes nothing when there are no changes.
func WriteUnified(w io.Writer, a, b Side, ops []diff.Op, context int) error {
	if diff.Identical(ops) {
		return nil
	}
	if context < 0 {
		context = 0
	}
	bw := bufio.NewWriter(w)
	header := func(prefix string, s Side) {
		if s.ModTime.IsZero() {
			fmt.Fprintf(bw, "%s %s\n", prefix, s.Name)
		} else {
			fmt.Fprintf(bw, "%s %s\t%s\n", prefix, s.Name, s.ModTime.Format(timeLayout))
		}
	}
	header("---", a)
	header("+++", b)

	for _, h := range hunks(ops, context) {
		writeHunk(bw, a, b, ops[h.start:h.end])
	}
	return bw.Flush()
}

type span struct{ start, end int } // half-open range of op indexes

// hunks groups changes that are within 2*context lines of each other.
func hunks(ops []diff.Op, context int) []span {
	var out []span
	for i := 0; i < len(ops); {
		if ops[i].Kind == diff.OpEqual {
			i++
			continue
		}
		start := max(0, i-context)
		// Extend through further changes while the equal gap between them
		// is small enough that their context would overlap.
		end := i
		for {
			for end < len(ops) && ops[end].Kind != diff.OpEqual {
				end++
			}
			gap := end
			for gap < len(ops) && ops[gap].Kind == diff.OpEqual {
				gap++
			}
			if gap < len(ops) && gap-end <= 2*context {
				end = gap
				continue
			}
			break
		}
		stop := min(len(ops), end+context)
		// Merge with the previous hunk if their context touches.
		if n := len(out); n > 0 && start <= out[n-1].end {
			out[n-1].end = stop
		} else {
			out = append(out, span{start, stop})
		}
		i = end
	}
	return out
}

func writeHunk(w *bufio.Writer, a, b Side, ops []diff.Op) {
	first := ops[0]
	var na, nb int
	for _, op := range ops {
		if op.Kind != diff.OpInsert {
			na++
		}
		if op.Kind != diff.OpDelete {
			nb++
		}
	}
	fmt.Fprintf(w, "@@ -%s +%s @@\n", hunkRange(first.A, na), hunkRange(first.B, nb))

	for _, op := range ops {
		switch op.Kind {
		case diff.OpEqual:
			writeLine(w, ' ', a, op.A)
		case diff.OpDelete:
			writeLine(w, '-', a, op.A)
		case diff.OpInsert:
			writeLine(w, '+', b, op.B)
		}
	}
}

// hunkRange formats a 0-based start and a count the way diff -u does: an
// empty range names the line before it, and ",1" is omitted.
func hunkRange(start, count int) string {
	switch count {
	case 0:
		return fmt.Sprintf("%d,0", start)
	case 1:
		return fmt.Sprintf("%d", start+1)
	}
	return fmt.Sprintf("%d,%d", start+1, count)
}

func writeLine(w *bufio.Writer, prefix byte, s Side, i int) {
	w.WriteByte(prefix)
	w.WriteString(s.Lines[i])
	w.WriteByte('\n')
	if i == len(s.Lines)-1 && !s.FinalNewline {
		w.WriteString("\\ No newline at end of file\n")
	}
}
