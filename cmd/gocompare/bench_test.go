package main

// Large-file benchmarks for the whole comparison pipeline (Plan.md 1.10):
// a 1,000,000-line, ~12 MB file, which covers both the 10 MB and the 1M-line
// targets. Run with:
//
//	go test ./cmd/gocompare -run '^$' -bench Large -benchmem -benchtime 3x

import (
	"fmt"
	"math/rand"
	"strings"
	"sync"
	"testing"

	"compare/internal/diff"
	"compare/internal/rules"
	"compare/internal/textio"
)

const largeLines = 1_000_000

type largePair struct {
	name        string
	left, right []byte
}

var (
	largeOnce  sync.Once
	largePairs []largePair
)

// genLarge builds the left file once and two right-hand variants:
//   - "1pct": 1% of lines edited, scattered (a typical revision);
//   - "manyblocks": a change block every 50 lines plus insertions and
//     deletions (stress: ~20,000 hunks).
func genLarge() []largePair {
	largeOnce.Do(func() {
		r := rand.New(rand.NewSource(1))
		lines := make([]string, largeLines)
		for i := range lines {
			lines[i] = fmt.Sprintf("line %07d", i)
		}
		left := strings.Join(lines, "\n") + "\n"

		pct := append([]string(nil), lines...)
		for i := 0; i < largeLines/100; i++ {
			k := r.Intn(largeLines)
			pct[k] = strings.Replace(pct[k], "line", "LINE", 1)
		}

		var many []string
		for i, l := range lines {
			switch {
			case i%97 == 0: // deleted
			case i%131 == 0:
				many = append(many, l, "inserted a", "inserted b")
			case i%50 == 0:
				many = append(many, l+" changed")
			default:
				many = append(many, l)
			}
		}
		largePairs = []largePair{
			{"1pct", []byte(left), []byte(strings.Join(pct, "\n") + "\n")},
			{"manyblocks", []byte(left), []byte(strings.Join(many, "\n") + "\n")},
		}
	})
	return largePairs
}

func BenchmarkLarge(b *testing.B) {
	for _, p := range genLarge() {
		b.Run(p.name, func(b *testing.B) {
			lf, _ := textio.Decode(p.left, textio.Options{})
			rf, _ := textio.Decode(p.right, textio.Options{})
			li, ri := rules.Input(lf, rules.Options{}), rules.Input(rf, rules.Options{})
			ops, _ := diff.Compare(li, ri, diff.Options{})
			rows := diff.Align(ops, lf.Lines, rf.Lines)

			b.Run("decode", func(b *testing.B) {
				b.SetBytes(int64(len(p.left)))
				for i := 0; i < b.N; i++ {
					textio.Decode(p.left, textio.Options{})
				}
			})
			b.Run("keys", func(b *testing.B) {
				for i := 0; i < b.N; i++ {
					rules.Input(lf, rules.Options{})
				}
			})
			b.Run("keys-ignore-case-space", func(b *testing.B) {
				o := rules.Options{IgnoreCase: true, IgnoreSpaceChange: true, IgnoreBlankLines: true}
				for i := 0; i < b.N; i++ {
					rules.Input(lf, o)
				}
			})
			for _, alg := range []diff.Algorithm{diff.Myers, diff.Histogram} {
				b.Run("diff-"+alg.String(), func(b *testing.B) {
					for i := 0; i < b.N; i++ {
						diff.Compare(li, ri, diff.Options{Algorithm: alg})
					}
				})
			}
			b.Run("align", func(b *testing.B) {
				for i := 0; i < b.N; i++ {
					diff.Align(ops, lf.Lines, rf.Lines)
				}
			})
			b.Run("intraline", func(b *testing.B) {
				for i := 0; i < b.N; i++ {
					diff.AddIntraline(rows, diff.Words)
				}
			})
			b.Run("end-to-end", func(b *testing.B) {
				for i := 0; i < b.N; i++ {
					lf, _ := textio.Decode(p.left, textio.Options{})
					rf, _ := textio.Decode(p.right, textio.Options{})
					ops, _ := diff.Compare(rules.Input(lf, rules.Options{}), rules.Input(rf, rules.Options{}), diff.Options{})
					rows := diff.Align(ops, lf.Lines, rf.Lines)
					diff.AddIntraline(rows, diff.Words)
					diff.Hunks(rows)
				}
			})
		})
	}
}
