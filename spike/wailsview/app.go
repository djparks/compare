package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"compare/internal/diff"
	"compare/internal/textio"
)

// App is bound to the frontend; its exported methods are callable from JS as
// window.go.main.App.<Method>.
type App struct {
	ctx  context.Context
	args []string
}

func (a *App) startup(ctx context.Context) { a.ctx = ctx }

// View is the payload sent over the bridge. It is deliberately compact
// (Risk 3 in Plan.md): each side's text once, plus one small triple per row.
type View struct {
	LeftName  string   `json:"leftName"`
	RightName string   `json:"rightName"`
	Left      []string `json:"left"`
	Right     []string `json:"right"`
	// Rows holds [kind, leftLineNum, rightLineNum]; a 0 line number is filler.
	// kind: 0 same, 1 changed, 2 left-only, 3 right-only (diff.RowKind).
	Rows       [][3]int `json:"rows"`
	DiffMillis float64  `json:"diffMillis"`
}

// Initial compares the two files given on the command line, or returns a
// generated sample.
func (a *App) Initial() (*View, error) {
	if len(a.args) == 2 {
		return a.Compare(a.args[0], a.args[1])
	}
	return a.Sample(2000), nil
}

// Compare diffs two files on disk.
func (a *App) Compare(leftPath, rightPath string) (*View, error) {
	l, err := textio.Load(leftPath)
	if err != nil {
		return nil, err
	}
	r, err := textio.Load(rightPath)
	if err != nil {
		return nil, err
	}
	if l.Binary || r.Binary {
		return nil, fmt.Errorf("binary files are not supported by the spike")
	}
	return buildView(leftPath, rightPath, l.Lines, r.Lines), nil
}

// Sample diffs two generated files of roughly n lines each.
func (a *App) Sample(n int) *View {
	left, right := sampleText(n)
	return buildView(fmt.Sprintf("sample-left (%d lines)", len(left)),
		fmt.Sprintf("sample-right (%d lines)", len(right)), left, right)
}

func buildView(leftName, rightName string, left, right []string) *View {
	start := time.Now()
	rows := diff.Align(diff.Lines(left, right), left, right)
	v := &View{
		LeftName: leftName, RightName: rightName,
		Left: left, Right: right,
		Rows: make([][3]int, len(rows)),
	}
	for i, r := range rows {
		v.Rows[i][0] = int(r.Kind)
		if r.Left != nil {
			v.Rows[i][1] = r.Left.Num
		}
		if r.Right != nil {
			v.Rows[i][2] = r.Right.Num
		}
	}
	v.DiffMillis = float64(time.Since(start).Microseconds()) / 1000
	return v
}

// sampleText builds a deterministic pair of files that exercises every row
// kind: the Beyond Compare "Gibberish" example at the top, then periodic
// changed lines, right-side deletions (left-only) and insertions (right-only),
// and a long line for horizontal scrolling.
func sampleText(n int) (left, right []string) {
	left = []string{"Gibberish", "1", "2", "3", "4"}
	right = []string{"Gibberish", "1", "2", "5", "4"}
	for i := 1; i <= n; i++ {
		line := fmt.Sprintf("%6d  the quick brown fox jumps over the lazy dog", i)
		left = append(left, line)
		switch {
		case i == 10:
			long := "LONG " + strings.Repeat("0123456789 ", 40)
			left[len(left)-1] = long
			right = append(right, long+"(end)")
		case i%97 == 0: // deleted on the right: 3 left-only rows
			left = append(left, line+" (a)", line+" (b)")
			i += 2
		case i%131 == 0: // inserted on the right: 5 right-only rows
			right = append(right, line)
			for j := 1; j <= 5; j++ {
				right = append(right, fmt.Sprintf("        inserted %d after %d", j, i))
			}
		case i%50 == 0:
			right = append(right, strings.Replace(line, "lazy", "sleepy", 1))
		default:
			right = append(right, line)
		}
	}
	return left, right
}
