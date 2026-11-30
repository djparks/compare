package ui

import (
	"strings"
	"testing"

	"compare/internal/settings"
	"compare/internal/table"
)

func TestCompareTable(t *testing.T) {
	dir := t.TempDir()
	l := write(t, dir, "a.csv", "id,name\n1,apple\n2,pear\n")
	r := write(t, dir, "b.csv", "id,name\n2,pear\n1,Apple\n3,kiwi\n")
	a := newApp(t)
	if k, _ := a.Classify(l, r); k != settings.Table {
		t.Errorf("Classify = %s", k)
	}
	v, err := a.CompareTable(TableRequest{Left: l, Right: r})
	if err != nil {
		t.Fatal(err)
	}
	// No keys yet: a row diff.
	if len(v.Result.Rows) == 0 || !v.Options.Header {
		t.Fatalf("view %+v", v.Result)
	}
	o := v.Options
	o.Keys, o.IgnoreCase = []int{0}, true
	filter := "diffs"
	v, err = a.CompareTable(TableRequest{Left: l, Right: r, Options: &o, Filter: &filter})
	if err != nil {
		t.Fatal(err)
	}
	kinds := ""
	for _, row := range v.Result.Rows {
		kinds += string("SCLR"[row.Kind])
	}
	if kinds != "SSR" {
		t.Errorf("keyed rows %q", kinds)
	}
	// The options and filter are remembered for the pair.
	again, _ := a.CompareTable(TableRequest{Left: l, Right: r})
	if len(again.Options.Keys) != 1 || !again.Options.IgnoreCase || again.Filter != "diffs" {
		t.Errorf("remembered %+v %q", again.Options, again.Filter)
	}
	info, err := a.SaveTableSession(l, r, again.Options, "diffs", "Fruit", "")
	if err != nil {
		t.Fatal(err)
	}
	named, _ := a.CompareTable(TableRequest{Left: l, Right: r, Session: info.ID})
	if named.Session == nil || named.Session.Name != "Fruit" {
		t.Errorf("named %+v", named.Session)
	}
	if _, err := a.CompareTable(TableRequest{Left: l, Right: dir + "/missing.csv"}); err == nil || !strings.Contains(err.Error(), "right") {
		t.Errorf("missing file: %v", err)
	}
	bad := table.Options{Delimiter: "ab"}
	if _, err := a.CompareTable(TableRequest{Left: l, Right: r, Options: &bad}); err == nil {
		t.Error("bad delimiter accepted")
	}
}
