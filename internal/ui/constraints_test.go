package ui

import (
	"os"
	"reflect"
	"strings"
	"testing"
)

func iso(side string, a, b int) IsolationSpec { return IsolationSpec{Side: side, Lines: [2]int{a, b}} }
func anc(l0, l1, r0, r1 int) AnchorSpec {
	return AnchorSpec{Left: [2]int{l0, l1}, Right: [2]int{r0, r1}}
}

func cset(anchors []AnchorSpec, isos ...IsolationSpec) *ConstraintSet {
	return &ConstraintSet{Anchors: anchors, Isolations: isos}
}

// The example from the Beyond Compare screenshots (Plan.md 4.10): left
// "Gibberish 1 2 3 4" against right "Gibberish 1 2 5 4". Unconstrained, 3
// and 5 share a changed row; Isolate on left "3" turns that into left-only
// "3" then right-only "5", and Remove Isolation brings the pair back.
func TestGibberishIsolateGolden(t *testing.T) {
	dir := t.TempDir()
	left := write(t, dir, "l.txt", "Gibberish\n1\n2\n3\n4\n")
	right := write(t, dir, "r.txt", "Gibberish\n1\n2\n5\n4\n")
	a := newApp(t)
	v, err := a.CompareText(left, right, "")
	if err != nil {
		t.Fatal(err)
	}
	plain := [][4]int{{0, 1, 1, 0}, {0, 2, 2, 0}, {0, 3, 3, 0}, {1, 4, 4, 0}, {0, 5, 5, 0}}
	if !reflect.DeepEqual(v.Rows, plain) {
		t.Fatalf("unconstrained rows = %v", v.Rows)
	}
	d, err := a.Rediff(v.ID, TextEdit{Constraints: cset(nil, iso("left", 4, 4))})
	if err != nil {
		t.Fatal(err)
	}
	isolated := [][4]int{{0, 1, 1, 0}, {0, 2, 2, 0}, {0, 3, 3, 0}, {2, 4, 0, 0}, {3, 0, 4, 0}, {0, 5, 5, 0}}
	if !reflect.DeepEqual(d.Rows, isolated) {
		t.Errorf("isolated rows = %v\nwant %v", d.Rows, isolated)
	}
	if want := [][3]int{{3, 5, 0}}; !reflect.DeepEqual(d.Hunks, want) {
		t.Errorf("hunks = %v", d.Hunks)
	}
	if !reflect.DeepEqual(d.Constraints.Isolations, []IsolationSpec{iso("left", 4, 4)}) {
		t.Errorf("applied = %+v", d.Constraints)
	}
	d, _ = a.Rediff(v.ID, TextEdit{Constraints: cset(nil)})
	if !reflect.DeepEqual(d.Rows, plain) {
		t.Errorf("after removing the isolation: %v", d.Rows)
	}
}

// Isolating one line of a three-line change re-pairs the rest (Plan.md 4.10).
func TestIsolateInBigHunkRepairs(t *testing.T) {
	dir := t.TempDir()
	left := write(t, dir, "l", "a\nx1\nx2\nx3\nz\n")
	right := write(t, dir, "r", "a\ny1\ny2\ny3\nz\n")
	a := newApp(t)
	v, _ := a.CompareText(left, right, "")
	d, err := a.Rediff(v.ID, TextEdit{Constraints: cset(nil, iso("left", 2, 2))})
	if err != nil {
		t.Fatal(err)
	}
	// x1 is alone; x2 and x3 pair with y1 and y2; y3 is left over.
	want := [][4]int{{0, 1, 1, 0}, {2, 2, 0, 0}, {1, 3, 2, 0}, {1, 4, 3, 0}, {3, 0, 4, 0}, {0, 5, 5, 0}}
	if !reflect.DeepEqual(d.Rows, want) {
		t.Errorf("rows = %v\nwant %v", d.Rows, want)
	}
}

func TestAlignWithSingleAndBlock(t *testing.T) {
	dir := t.TempDir()
	left := write(t, dir, "l", "head\nfoo()\nbar()\ntail\n")
	right := write(t, dir, "r", "head\nbar()\nnew\nfoo()\ntail\n")
	a := newApp(t)
	v, _ := a.CompareText(left, right, "")
	// Align left "foo()" (2) with right "foo()" (4).
	d, err := a.Rediff(v.ID, TextEdit{Constraints: cset([]AnchorSpec{anc(2, 2, 4, 4)})})
	if err != nil {
		t.Fatal(err)
	}
	if !hasRow(d.Rows, 0, 2, 4) {
		t.Errorf("foo() not aligned: %v", d.Rows)
	}
	// Align a block: left lines 2-3 with right lines 2-4.
	d, err = a.Rediff(v.ID, TextEdit{Constraints: cset([]AnchorSpec{anc(2, 3, 2, 4)})})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(d.Constraints.Anchors, []AnchorSpec{anc(2, 3, 2, 4)}) {
		t.Errorf("block not applied: %+v", d.Constraints)
	}
	if d.Rows[0] != [4]int{0, 1, 1, 0} || d.Rows[len(d.Rows)-1] != [4]int{0, 4, 5, 0} {
		t.Errorf("block leaked: %v", d.Rows)
	}
}

func hasRow(rows [][4]int, kind, l, r int) bool {
	for _, row := range rows {
		if row[0] == kind && row[1] == l && row[2] == r {
			return true
		}
	}
	return false
}

func TestSanitizeNewestWins(t *testing.T) {
	in := ConstraintSet{
		Anchors: []AnchorSpec{
			anc(1, 1, 5, 5), // crosses the newer one below: dropped
			anc(3, 3, 3, 3), // overlaps the newest on the left: dropped
			anc(9, 9, 9, 9), // out of range: dropped
			anc(2, 3, 1, 1), // newest: kept
		},
		Isolations: []IsolationSpec{iso("left", 3, 4), iso("right", 4, 4), iso("middle", 1, 1)},
	}
	out, dropped := in.sanitize(5, 5)
	want := ConstraintSet{Anchors: []AnchorSpec{anc(2, 3, 1, 1)}, Isolations: []IsolationSpec{iso("right", 4, 4)}}
	if !reflect.DeepEqual(out, want) || dropped != 5 {
		t.Errorf("sanitize = %+v, dropped %d", out, dropped)
	}
}

// Constraints are remembered per pair of files, by content: they come back
// when the pair is opened again (also swapped), follow their lines when the
// files change elsewhere, and are dropped with a notice when the line is gone.
func TestConstraintsRemembered(t *testing.T) {
	dir := t.TempDir()
	left := write(t, dir, "l.txt", "Gibberish\n1\n2\n3\n4\n")
	right := write(t, dir, "r.txt", "Gibberish\n1\n2\n5\n4\n")
	a := newApp(t)
	v, _ := a.CompareText(left, right, "")
	a.Rediff(v.ID, TextEdit{Constraints: cset([]AnchorSpec{anc(1, 1, 1, 1)}, iso("left", 4, 4))})
	a.CloseText(v.ID)

	v, err := a.CompareText(left, right, "")
	if err != nil {
		t.Fatal(err)
	}
	want := ConstraintSet{Anchors: []AnchorSpec{anc(1, 1, 1, 1)}, Isolations: []IsolationSpec{iso("left", 4, 4)}}
	if !reflect.DeepEqual(v.Constraints, want) || !hasRow(v.Rows, 2, 4, 0) || v.Notice != "" {
		t.Errorf("reopened: %+v rows %v notice %q", v.Constraints, v.Rows, v.Notice)
	}
	a.CloseText(v.ID)

	// Swapped, the sides swap too.
	v, _ = a.CompareText(right, left, "")
	if !reflect.DeepEqual(v.Constraints.Isolations, []IsolationSpec{iso("right", 4, 4)}) {
		t.Errorf("swapped: %+v", v.Constraints)
	}
	a.CloseText(v.ID)

	// Lines inserted above elsewhere: the isolation follows "3".
	os.WriteFile(left, []byte("new\nlines\nGibberish\n1\n2\n3\n4\n"), 0o644)
	v, _ = a.CompareText(left, right, "")
	if !reflect.DeepEqual(v.Constraints.Isolations, []IsolationSpec{iso("left", 6, 6)}) {
		t.Errorf("after insert: %+v", v.Constraints)
	}

	// Reloading after "3" is deleted elsewhere drops it, with a notice.
	os.WriteFile(left, []byte("new\nlines\nGibberish\n1\n2\n4\n"), 0o644)
	v2, err := a.ReloadText(v.ID, "left", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(v2.Constraints.Isolations) != 0 || len(v2.Constraints.Anchors) != 1 || !strings.Contains(v2.Notice, "removed") {
		t.Errorf("after delete: %+v notice %q", v2.Constraints, v2.Notice)
	}
}
