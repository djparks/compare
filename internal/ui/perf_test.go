package ui

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"path/filepath"
	"strings"
	"testing"

	"compare/internal/table"
)

// codeLines makes n lines of Go-like code with many repeated lines (braces,
// returns, blank lines), the hard case for move detection and pairing.
func codeLines(n int, rng *rand.Rand) []string {
	out := make([]string, 0, n)
	for len(out) < n {
		f := len(out)
		out = append(out,
			fmt.Sprintf("// fn%d does something useful", f),
			fmt.Sprintf("func fn%d(x int) (int, error) {", f),
			"\tif x < 0 {",
			"\t\treturn 0, errNegative",
			"\t}",
			fmt.Sprintf("\ty := x * %d // scale", rng.Intn(100)),
			"\treturn y, nil",
			"}",
			"",
		)
	}
	return out[:n]
}

// BenchmarkRediffHard: 100k lines of code, 2% of lines edited, 1% deleted,
// 20 blocks moved, and big rewritten runs (similarity pairing's worst case),
// with Go rules (comments unimportant) and move detection on.
func BenchmarkRediffHard(b *testing.B) {
	rng := rand.New(rand.NewSource(1))
	left := codeLines(100_000, rng)
	right := append([]string(nil), left...)
	for i := range right {
		switch r := rng.Intn(100); {
		case r < 2:
			right[i] = strings.Replace(right[i], "x", "value", 1)
		case r < 3:
			right[i] = "\t// removed"
		}
	}
	// Big rewritten runs: 200 lines replaced by 200 similar lines.
	for k := 0; k < 10; k++ {
		at := rng.Intn(len(right) - 300)
		for j := 0; j < 200; j++ {
			right[at+j] = fmt.Sprintf("\tz%d := compute(%d, %d) // rewritten", j, k, j)
		}
	}
	// Moved blocks.
	for k := 0; k < 20; k++ {
		at := rng.Intn(len(right) - 20)
		blk := append([]string(nil), right[at:at+9]...)
		right = append(right[:at], right[at+9:]...)
		to := rng.Intn(len(right))
		right = append(right[:to], append(blk, right[to:]...)...)
	}
	dir := b.TempDir()
	l, r := filepath.Join(dir, "l.go"), filepath.Join(dir, "r.go")
	writeB(b, l, strings.Join(left, "\n")+"\n")
	writeB(b, r, strings.Join(right, "\n")+"\n")
	a := New(openStore(b), nil, "bench")
	defer a.shutdown()
	v, err := a.CompareText(l, r, "")
	if err != nil {
		b.Fatal(err)
	}
	b.ReportMetric(float64(len(v.Moves)), "moves")
	text := strings.Join(left, "\n")
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		d, err := a.Rediff(v.ID, TextEdit{Left: &text})
		if err != nil {
			b.Fatal(err)
		}
		if _, err := json.Marshal(d); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkTableKeyed: two 200k-row tables, reordered, 1% changed, keyed by
// the first column.
func BenchmarkTableKeyed(b *testing.B) {
	rng := rand.New(rand.NewSource(2))
	var lb, rb strings.Builder
	lb.WriteString("id,name,qty,price\n")
	rb.WriteString("id,name,qty,price\n")
	rows := make([]string, 200_000)
	for i := range rows {
		rows[i] = fmt.Sprintf("%d,item %d,%d,%d.%02d", i, i, rng.Intn(100), rng.Intn(50), rng.Intn(100))
		lb.WriteString(rows[i] + "\n")
	}
	rng.Shuffle(len(rows), func(i, j int) { rows[i], rows[j] = rows[j], rows[i] })
	for i, row := range rows {
		if i%100 == 0 {
			row += "9"
		}
		rb.WriteString(row + "\n")
	}
	dir := b.TempDir()
	l, r := filepath.Join(dir, "l.csv"), filepath.Join(dir, "r.csv")
	writeB(b, l, lb.String())
	writeB(b, r, rb.String())
	a := New(openStore(b), nil, "bench")
	o := table.DefaultOptions()
	o.Keys = []int{0}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		v, err := a.CompareTable(TableRequest{Left: l, Right: r, Options: &o})
		if err != nil {
			b.Fatal(err)
		}
		if _, err := json.Marshal(v); err != nil {
			b.Fatal(err)
		}
	}
}
