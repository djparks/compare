package table

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"compare/internal/textio"
)

func parse(t *testing.T, text string, header bool) *Table {
	t.Helper()
	tb, err := Parse(text, ",", header)
	if err != nil {
		t.Fatal(err)
	}
	return tb
}

// rows renders a result as "kind L R [diff cols]".
func rows(res Result) []string {
	var out []string
	for _, r := range res.Rows {
		s := []string{"same", "changed", "left-only", "right-only"}[r.Kind]
		s += " " + itoa(r.Left) + " " + itoa(r.Right)
		for _, d := range r.Diff {
			s += " " + res.Columns[d].Name
		}
		out = append(out, s)
	}
	return out
}

func itoa(i int) string {
	if i < 0 {
		return "-"
	}
	return string(rune('0' + i))
}

func TestCompareByKey(t *testing.T) {
	l := parse(t, "id,name,qty\n1,apple,3\n2,pear,5\n3,plum,1\n4,fig,2\n", true)
	// Reordered, one changed, one removed, one added; an extra column.
	r := parse(t, "id,qty,name,note\n3,1,plum,x\n1,4,apple,\n5,9,kiwi,\n2,5,pear,\n", true)
	res := Compare(l, r, Options{Header: true, Keys: []int{0}})
	cols := []Column{{"id", 0, 0}, {"name", 1, 2}, {"qty", 2, 1}, {"note", -1, 3}}
	if !reflect.DeepEqual(res.Columns, cols) {
		t.Errorf("columns %+v", res.Columns)
	}
	want := []string{
		"changed 0 1 qty",  // apple: qty 3 → 4 (note "" equals missing)
		"right-only - 2",   // kiwi
		"same 1 3",         // pear
		"changed 2 0 note", // plum: note x
		"left-only 3 -",    // fig
	}
	if got := rows(res); !reflect.DeepEqual(got, want) {
		t.Errorf("rows\n got %q\nwant %q", got, want)
	}
}

func TestReorderedKeysAllMatch(t *testing.T) {
	l := parse(t, "k,v\na,1\nb,2\n", true)
	r := parse(t, "k,v\nb,2\na,1\n", true)
	got := rows(Compare(l, r, Options{Header: true, Keys: []int{0}}))
	for _, g := range got {
		if !strings.HasPrefix(g, "same") {
			t.Errorf("reordered rows didn't all match: %q", got)
		}
	}
}

func TestCompareWithoutKeys(t *testing.T) {
	l := parse(t, "a,1\nb,2\nc,3\n", false)
	r := parse(t, "a,1\nnew,0\nb,2\nc,30\n", false)
	res := Compare(l, r, Options{})
	want := []string{"same 0 0", "right-only - 1", "same 1 2", "changed 2 3 B"}
	if got := rows(res); !reflect.DeepEqual(got, want) {
		t.Errorf("rows %q", got)
	}
	if res.Columns[0].Name != "A" || res.Columns[1].Name != "B" {
		t.Errorf("columns %+v", res.Columns)
	}
}

func TestCellOptionsAndDuplicates(t *testing.T) {
	l := parse(t, "k,v\nx, Apple \nx,b\n", true)
	r := parse(t, "k,v\nx,apple\nx,B\n", true)
	if got := rows(Compare(l, r, Options{Header: true, Keys: []int{0}})); got[0] != "changed 0 0 v" {
		t.Errorf("exact: %q", got)
	}
	res := Compare(l, r, Options{Header: true, Keys: []int{0}, IgnoreCase: true, TrimSpace: true})
	if got := rows(res); !reflect.DeepEqual(got, []string{"same 0 0", "same 1 1"}) || res.DuplicateKeys != 2 {
		t.Errorf("ignoring case/space: %q, dups %d", got, res.DuplicateKeys)
	}
}

func TestLoadAndDetect(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) string {
		p := filepath.Join(dir, name)
		os.WriteFile(p, []byte(text), 0o644)
		return p
	}
	semi := write("a.csv", "a;b;c\n1;2;3\n\"x;y\";5;6\n")
	tb, err := Load(semi, Options{Header: true}, textio.Windows1252)
	if err != nil || tb.Delimiter != ";" || len(tb.Rows) != 2 || tb.Rows[1][0] != "x;y" {
		t.Fatalf("semicolon: %+v %v", tb, err)
	}
	tsv := write("b.tsv", "a\tb\n1\t2\n")
	if tb, _ := Load(tsv, Options{}, textio.Windows1252); tb.Delimiter != "\t" || len(tb.Rows) != 2 {
		t.Errorf("tsv: %+v", tb)
	}
	ragged := write("c.csv", "a,b\n1\n1,2,3\n")
	if tb, err := Load(ragged, Options{Header: true}, textio.Windows1252); err != nil || len(tb.Rows) != 2 {
		t.Errorf("ragged rows: %+v %v", tb, err)
	}
	if _, err := Parse("a", ",,", false); err == nil {
		t.Error("two-character delimiter accepted")
	}
	if !IsTable("/x/Y.CSV") || IsTable("/x/y.txt") {
		t.Error("IsTable")
	}
	if columnName(0) != "A" || columnName(25) != "Z" || columnName(26) != "AA" || columnName(27) != "AB" {
		t.Error("column names")
	}
}
