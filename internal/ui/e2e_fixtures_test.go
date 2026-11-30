package ui

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"compare/internal/fsx"
	"compare/internal/settings"
	"compare/internal/table"
)

var updateFixtures = flag.Bool("update", false, "rewrite frontend/e2e/fixtures.json")

// TestE2EFixtures records what the real backend returns for the UI smoke
// tests' sample files (frontend/e2e). The Playwright tests replay these
// answers in place of the Go side, so the frontend is tested against real
// backend output. Run with -update after a change to the backend's
// answers, and review the diff.
func TestE2EFixtures(t *testing.T) {
	root := t.TempDir()
	when := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	files := map[string]string{
		"left.go":     "package shop\n\n// Total returns the price.\nfunc Total(price, qty int) int {\n\treturn price * qty\n}\n\nfunc Tax(t int) int { return t / 10 }\n",
		"right.go":    "package shop\n\n// Total returns the cost.\nfunc Total(price, quantity int) int {\n\tlog.Println(\"total\")\n\treturn price * quantity\n}\n\nfunc Tax(t int) int { return t / 10 }\n",
		"L/a.txt":     "same\n",
		"L/b.txt":     "left\n",
		"L/only.txt":  "only on the left\n",
		"L/sub/c.txt": "c\n",
		"R/a.txt":     "same\n",
		"R/b.txt":     "right, longer\n",
		"R/sub/c.txt": "c\n",
		"R/extra.txt": "only on the right\n",
		"left.csv":    "id,name,qty\n1,apple,3\n2,pear,5\n3,plum,1\n",
		"right.csv":   "id,name,qty\n3,plum,1\n1,apple,4\n4,kiwi,9\n",
	}
	for name, body := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		os.Chtimes(p, when, when)
	}
	for _, d := range []string{"L", "L/sub", "R", "R/sub"} {
		os.Chtimes(filepath.Join(root, d), when, when)
	}
	p := func(name string) string { return filepath.Join(root, name) }

	a := newApp(t)
	fx := map[string]any{}
	st := a.Settings()
	fx["Settings"] = st
	fx["DefaultFileTypes"] = a.DefaultFileTypes()
	fx["Classify"] = map[string]settings.Kind{}
	for _, pair := range [][2]string{{"left.go", "right.go"}, {"L", "R"}, {"left.csv", "right.csv"}} {
		k, err := a.Classify(p(pair[0]), p(pair[1]))
		if err != nil {
			t.Fatal(err)
		}
		fx["Classify"].(map[string]settings.Kind)["/e2e/"+pair[0]+"|/e2e/"+pair[1]] = k
	}
	tv, err := a.CompareText(p("left.go"), p("right.go"), "")
	if err != nil {
		t.Fatal(err)
	}
	tv.DiffMillis = 0
	fx["CompareText"] = tv

	open, err := a.OpenFolder(p("L"), p("R"), settings.Folder, "")
	if err != nil {
		t.Fatal(err)
	}
	o := fsx.DefaultOptions()
	o.Method = fsx.Content
	fv, err := a.ScanFolder(open.ID, &o)
	if err != nil {
		t.Fatal(err)
	}
	fv.Millis = 0
	fx["OpenFolder"] = open
	fx["ScanFolder"] = fv

	tbl, err := a.CompareTable(TableRequest{Left: p("left.csv"), Right: p("right.csv")})
	if err != nil {
		t.Fatal(err)
	}
	tbl.Millis = 0
	fx["CompareTable"] = tbl
	keyed := table.DefaultOptions()
	keyed.Keys = []int{0}
	tk, err := a.CompareTable(TableRequest{Left: p("left.csv"), Right: p("right.csv"), Options: &keyed})
	if err != nil {
		t.Fatal(err)
	}
	tk.Millis = 0
	fx["CompareTable:keyed"] = tk

	b, err := json.MarshalIndent(fx, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	// Machine-specific paths become /e2e/…, and file times (formatted in the
	// local zone) UTC, so the fixtures are the same on every machine.
	b = bytes.ReplaceAll(b, []byte(strings.TrimSuffix(root, "/")), []byte("/e2e"))
	b = bytes.ReplaceAll(b, []byte(when.Local().Format(time.RFC3339)), []byte(when.UTC().Format(time.RFC3339)))
	b = append(b, '\n')
	path := filepath.Join("..", "..", "frontend", "e2e", "fixtures.json")
	if *updateFixtures {
		if err := os.WriteFile(path, b, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run: go test ./internal/ui -run E2EFixtures -update)", err)
	}
	if !bytes.Equal(want, b) {
		t.Errorf("%s is out of date: the backend's answers changed. Run go test ./internal/ui -run E2EFixtures -update and review the diff.", path)
	}
}
