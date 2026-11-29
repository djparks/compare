package diff

// Hunk is a run of consecutive rows that differ, the unit of "next/previous
// difference" navigation and of "diff 3 of 17".
type Hunk struct {
	Start int `json:"start"` // first row index
	End   int `json:"end"`   // one past the last row index
	// Unimportant is true when every row in the hunk is an ignored
	// difference, so navigation can skip it (BC's "Minor" toggle off).
	Unimportant bool `json:"unimportant,omitempty"`
}

// differs reports whether a row is part of a difference: anything but a
// same row with identical text.
func (r *AlignedRow) differs() bool {
	return r.Kind != RowSame || r.Unimportant
}

// Hunks groups rows into hunks.
func Hunks(rows []AlignedRow) []Hunk {
	var hunks []Hunk
	for i := 0; i < len(rows); {
		if !rows[i].differs() {
			i++
			continue
		}
		h := Hunk{Start: i, Unimportant: true}
		for ; i < len(rows) && rows[i].differs(); i++ {
			h.Unimportant = h.Unimportant && rows[i].Unimportant
		}
		h.End = i
		hunks = append(hunks, h)
	}
	return hunks
}
