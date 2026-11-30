package ui

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"compare/internal/settings"
)

func writeB(b *testing.B, p, content string) {
	b.Helper()
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		b.Fatal(err)
	}
}

func openStore(b *testing.B) *settings.Store {
	return settings.Open(filepath.Join(b.TempDir(), "config"))
}

// BenchmarkRediff measures what one edit costs on the Go side (Plan.md
// 3.8.3: a full re-diff unless benchmarks show incremental is needed): the
// edited side's whole text arrives, is split, compared again and encoded as
// JSON for the frontend.
func BenchmarkRediff(b *testing.B) {
	for _, n := range []int{10_000, 100_000} {
		b.Run(fmt.Sprintf("%dk-lines", n/1000), func(b *testing.B) {
			dir := b.TempDir()
			var lb, rb strings.Builder
			for i := 0; i < n; i++ {
				line := fmt.Sprintf("line %06d the quick brown fox jumps over the lazy dog", i)
				lb.WriteString(line + "\n")
				if i%100 == 0 { // 1% changed
					line = strings.Replace(line, "lazy", "sleepy", 1)
				}
				rb.WriteString(line + "\n")
			}
			left := filepath.Join(dir, "l.txt")
			right := filepath.Join(dir, "r.txt")
			writeB(b, left, lb.String())
			writeB(b, right, rb.String())
			a := New(openStore(b), nil, "bench")
			v, err := a.CompareText(left, right, "")
			if err != nil {
				b.Fatal(err)
			}
			defer a.shutdown()
			// The editor's text: lines joined with "\n", one character typed.
			text := strings.TrimSuffix(lb.String(), "\n")
			edited := text[:len(text)/2] + "x" + text[len(text)/2:]
			b.SetBytes(int64(len(edited)))
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				t := edited
				if i%2 == 1 {
					t = text
				}
				d, err := a.Rediff(v.ID, TextEdit{Left: &t})
				if err != nil {
					b.Fatal(err)
				}
				if _, err := json.Marshal(d); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
