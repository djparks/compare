package diff

import "fmt"

// RowKind classifies an aligned row.
type RowKind uint8

const (
	// RowSame means both sides hold equal lines.
	RowSame RowKind = iota
	// RowChanged means both sides hold a line, and they differ.
	RowChanged
	// RowLeftOnly means only the left side has a line; the right is filler.
	RowLeftOnly
	// RowRightOnly means only the right side has a line; the left is filler.
	RowRightOnly
)

var rowKindNames = [...]string{"same", "changed", "left-only", "right-only"}

func (k RowKind) String() string {
	if int(k) < len(rowKindNames) {
		return rowKindNames[k]
	}
	return fmt.Sprintf("RowKind(%d)", k)
}

// MarshalText encodes the kind as its name, so JSON output is readable.
func (k RowKind) MarshalText() ([]byte, error) { return []byte(k.String()), nil }

// UnmarshalText decodes a kind name.
func (k *RowKind) UnmarshalText(b []byte) error {
	for i, n := range rowKindNames {
		if n == string(b) {
			*k = RowKind(i)
			return nil
		}
	}
	return fmt.Errorf("diff: unknown row kind %q", b)
}

// Line is one line of a file as shown in the view.
type Line struct {
	Num  int    `json:"num"` // 1-based line number in its file
	Text string `json:"text"`
}

// AlignedRow is one visual row of a side-by-side view. A nil side is a
// filler row that keeps both panes in step.
type AlignedRow struct {
	Kind  RowKind `json:"kind"`
	Left  *Line   `json:"left"`
	Right *Line   `json:"right"`
}

// Align turns an edit script into aligned rows. left and right hold the
// display text (which may differ from the comparison keys given to Lines).
//
// Within each change run the deleted and inserted lines are paired in order
// as changed rows; the remainder becomes left-only or right-only rows.
// Phase 7 replaces in-order pairing with similarity scoring, and Phase 4
// makes pairing honour isolations.
func Align(ops []Op, left, right []string) []AlignedRow {
	rows := make([]AlignedRow, 0, len(ops))
	lineAt := func(lines []string, i int) *Line { return &Line{Num: i + 1, Text: lines[i]} }

	for i := 0; i < len(ops); {
		if ops[i].Kind == OpEqual {
			rows = append(rows, AlignedRow{RowSame, lineAt(left, ops[i].A), lineAt(right, ops[i].B)})
			i++
			continue
		}
		var dels, ins []int
		for ; i < len(ops) && ops[i].Kind != OpEqual; i++ {
			if ops[i].Kind == OpDelete {
				dels = append(dels, ops[i].A)
			} else {
				ins = append(ins, ops[i].B)
			}
		}
		n := min(len(dels), len(ins))
		for j := 0; j < n; j++ {
			rows = append(rows, AlignedRow{RowChanged, lineAt(left, dels[j]), lineAt(right, ins[j])})
		}
		for _, a := range dels[n:] {
			rows = append(rows, AlignedRow{RowLeftOnly, lineAt(left, a), nil})
		}
		for _, b := range ins[n:] {
			rows = append(rows, AlignedRow{RowRightOnly, nil, lineAt(right, b)})
		}
	}
	return rows
}

// Identical reports whether an edit script contains no changes.
func Identical(ops []Op) bool {
	for _, op := range ops {
		if op.Kind != OpEqual {
			return false
		}
	}
	return true
}
