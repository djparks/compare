package fsx

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"compare/internal/rules"
)

var base = time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)

// tree creates files under dir from a spec: "path" → content, a path
// ending in "/" is an empty folder. Every file gets the time base.
func tree(t *testing.T, dir string, spec map[string]string) {
	t.Helper()
	for p, content := range spec {
		full := filepath.Join(dir, filepath.FromSlash(p))
		if strings.HasSuffix(p, "/") {
			must(t, os.MkdirAll(full, 0o755))
			continue
		}
		must(t, os.MkdirAll(filepath.Dir(full), 0o755))
		must(t, os.WriteFile(full, []byte(content), 0o644))
		must(t, os.Chtimes(full, base, base))
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func setTime(t *testing.T, p string, tm time.Time) {
	t.Helper()
	must(t, os.Chtimes(p, tm, tm))
}

func pair(t *testing.T, l, r map[string]string) (string, string) {
	t.Helper()
	root := t.TempDir()
	left, right := filepath.Join(root, "L"), filepath.Join(root, "R")
	must(t, os.Mkdir(left, 0o755))
	must(t, os.Mkdir(right, 0o755))
	tree(t, left, l)
	tree(t, right, r)
	return left, right
}

func run(t *testing.T, left, right string, o Options) *Result {
	t.Helper()
	if o.Method == "" {
		o.Method = Quick
		o.TimeTolerance = 2
	}
	if o.CaseNames == "" {
		o.CaseNames = "off"
	}
	res, err := Compare(context.Background(), left, right, o, nil)
	must(t, err)
	return res
}

// statuses lists "key status[ newer]" for every entry, in tree order.
func statuses(r *Result) []string {
	var out []string
	r.Root.Walk(func(e *Entry) bool {
		if e.parent == nil {
			return true
		}
		s := e.Key + " " + string(e.Status)
		if e.Newer != "" {
			s += " " + string(e.Newer)
		}
		if e.Aligned {
			s += " aligned"
		}
		out = append(out, s)
		return true
	})
	return out
}

func eq(t *testing.T, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("got\n  %s\nwant\n  %s", strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

func TestCompareMethods(t *testing.T) {
	l := map[string]string{
		"same.txt":    "a",
		"size.txt":    "short",
		"touched.txt": "x",
		"content.txt": "abc",
		"space.txt":   "a  b\n",
		"only-l.txt":  "l",
		"dir/a.txt":   "a",
		"dir/sub/":    "",
		"ldir/x.txt":  "x",
	}
	r := map[string]string{
		"same.txt":    "a",
		"size.txt":    "longer",
		"touched.txt": "x",
		"content.txt": "abd",
		"space.txt":   "a b\n",
		"only-r.txt":  "r",
		"dir/a.txt":   "a",
		"dir/sub/":    "",
	}
	left, right := pair(t, l, r)
	setTime(t, filepath.Join(right, "touched.txt"), base.Add(time.Hour+time.Minute))
	setTime(t, filepath.Join(left, "size.txt"), base.Add(time.Minute))

	quick := run(t, left, right, Options{Method: Quick, TimeTolerance: 2})
	eq(t, statuses(quick), []string{
		"dir same", "dir/sub same", "dir/a.txt same",
		"ldir left-only", "ldir/x.txt left-only",
		"content.txt same", // same size and time: quick can't tell
		"only-l.txt left-only", "only-r.txt right-only",
		"same.txt same", "size.txt different left",
		"space.txt different", "touched.txt different right",
	})
	if c := quick.Root.Counts; c.Same != 3 || c.Different != 3 || c.LeftOnly != 2 || c.RightOnly != 1 || c.LeftNewer != 1 || c.RightNewer != 1 {
		t.Errorf("root counts %+v", c)
	}
	if quick.Root.Status != Different {
		t.Errorf("root status %s", quick.Root.Status)
	}

	content := run(t, left, right, Options{Method: Content, TimeTolerance: 2})
	eq(t, statuses(content), []string{
		"dir same", "dir/sub same", "dir/a.txt same",
		"ldir left-only", "ldir/x.txt left-only",
		"content.txt different",
		"only-l.txt left-only", "only-r.txt right-only",
		"same.txt same", "size.txt different left",
		"space.txt different", "touched.txt same", // same bytes, times ignored
	})

	ru := run(t, left, right, Options{Method: Rules, TimeTolerance: 2, Text: rules.Options{IgnoreSpaceChange: true}})
	got := statuses(ru)
	if !slices.Contains(got, "space.txt unimportant") || !slices.Contains(got, "content.txt different") {
		t.Errorf("rules: %v", got)
	}
}

func TestFolderRollup(t *testing.T) {
	left, right := pair(t,
		map[string]string{"a/b/c.txt": "1", "a/same.txt": "s", "e/": "", "u/x.txt": "a b"},
		map[string]string{"a/b/c.txt": "2", "a/same.txt": "s", "u/x.txt": "a  b"})
	res := run(t, left, right, Options{Method: Rules, Text: rules.Options{IgnoreSpaceChange: true}})
	eq(t, statuses(res), []string{
		"a different", "a/b different", "a/b/c.txt different", "a/same.txt same",
		"e left-only",
		"u unimportant", "u/x.txt unimportant",
	})
	if c := res.Find("a").Counts; c.Different != 1 || c.Same != 1 {
		t.Errorf("a counts %+v", c)
	}
	// An empty folder on one side makes its parent different.
	left2, right2 := pair(t, map[string]string{"p/q/": "", "p/f": "x"}, map[string]string{"p/f": "x"})
	eq(t, statuses(run(t, left2, right2, Options{})), []string{"p different", "p/q left-only", "p/f same"})
}

func TestTimeTolerance(t *testing.T) {
	left, right := pair(t, map[string]string{"a": "x", "b": "x", "c": "x"}, map[string]string{"a": "x", "b": "x", "c": "x"})
	setTime(t, filepath.Join(right, "a"), base.Add(2*time.Second))
	setTime(t, filepath.Join(right, "b"), base.Add(time.Hour+time.Second))
	setTime(t, filepath.Join(right, "c"), base.Add(-3*time.Hour))
	eq(t, statuses(run(t, left, right, Options{Method: Quick, TimeTolerance: 2})),
		[]string{"a same", "b different right", "c different left"})
	eq(t, statuses(run(t, left, right, Options{Method: Quick, TimeTolerance: 2, IgnoreHourOffsets: true})),
		[]string{"a same", "b same", "c same"})
	eq(t, statuses(run(t, left, right, Options{Method: Quick, TimeTolerance: 0, IgnoreHourOffsets: true})),
		[]string{"a different right", "b different right", "c same"})
}

func TestFilters(t *testing.T) {
	spec := map[string]string{
		"main.go":              "x",
		"README.md":            "x",
		"node_modules/m/i.js":  "x",
		"docs/a.md":            "x",
		"docs/deep/b.md":       "x",
		"src/x.go":             "x",
		"src/gen/y.go":         "x",
		"build/out.bin":        "x",
		"keep/important.log":   "x",
		"keep/other.log":       "x",
		".gitignore":           "build/\n*.log\n!important.log\n",
		"empty/":               "",
		"src/.gitignore":       "/gen\n",
		"node_modules/.keep":   "",
		"docs/deep/x.go":       "x",
		"docs/deep/more/z.txt": "x",
	}
	left, right := pair(t, spec, spec)

	keys := func(r *Result) []string {
		var out []string
		r.Root.Walk(func(e *Entry) bool {
			if e.parent != nil {
				out = append(out, e.Key)
			}
			return true
		})
		sort.Strings(out)
		return out
	}

	ex := run(t, left, right, Options{Exclude: []string{"node_modules", "docs/deep", "*.md"}})
	eq(t, keys(ex), []string{".gitignore", "build", "build/out.bin", "docs", "empty", "keep", "keep/important.log", "keep/other.log", "main.go", "src", "src/.gitignore", "src/gen", "src/gen/y.go", "src/x.go"})

	inc := run(t, left, right, Options{Include: []string{"*.go"}, Exclude: []string{"node_modules"}})
	eq(t, keys(inc), []string{"docs", "docs/deep", "docs/deep/x.go", "main.go", "src", "src/gen", "src/gen/y.go", "src/x.go"})

	gi := run(t, left, right, Options{GitIgnore: true, Exclude: []string{"node_modules", "docs"}})
	eq(t, keys(gi), []string{".gitignore", "README.md", "empty", "keep", "keep/important.log", "main.go", "src", "src/.gitignore", "src/x.go"})

	// Ignored on one side only: hidden on both.
	must(t, os.WriteFile(filepath.Join(right, ".gitignore"), []byte("main.go\n"), 0o644))
	gi2 := run(t, left, right, Options{GitIgnore: true, Exclude: []string{"node_modules", "docs", "keep", "src", "empty", "build"}})
	eq(t, keys(gi2), []string{".gitignore", "README.md"})
}

func TestPatterns(t *testing.T) {
	cases := []struct {
		pat, path string
		dir, want bool
	}{
		{"*.go", "a/b/c.go", false, true},
		{"*.go", "a/b/c.got", false, false},
		{"docs/*.md", "docs/a.md", false, true},
		{"docs/*.md", "x/docs/a.md", false, false},
		{"/docs", "docs", true, true},
		{"**/gen", "a/b/gen", true, true},
		{"a/**/z", "a/z", false, true},
		{"a/**/z", "a/b/c/z", false, true},
		{"a/**", "a/b/c", false, true},
		{"build/", "build", false, false},
		{"build/", "x/build", true, true},
	}
	for _, c := range cases {
		pt, ok := parsePattern(c.pat)
		if !ok {
			t.Fatalf("parse %q", c.pat)
		}
		if got := pt.match(c.path, c.dir); got != c.want {
			t.Errorf("%q ~ %q (dir %v) = %v", c.pat, c.path, c.dir, got)
		}
	}
	if got := SplitPatterns(" *.go, node_modules ;\n.git,,"); !slices.Equal(got, []string{"*.go", "node_modules", ".git"}) {
		t.Errorf("split %q", got)
	}
}

func TestSymlinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows")
	}
	left, right := pair(t, map[string]string{"real/f.txt": "x", "target.txt": "t"}, map[string]string{"real/f.txt": "x", "target.txt": "t", "link.txt": "t"})
	must(t, os.Symlink("target.txt", filepath.Join(left, "link.txt")))
	must(t, os.Symlink("..", filepath.Join(left, "real", "loop"))) // cycle
	must(t, os.Symlink("real", filepath.Join(right, "dirlink")))
	must(t, os.Symlink("real", filepath.Join(left, "dirlink")))

	f := run(t, left, right, Options{Method: Content, Symlinks: Follow})
	got := statuses(f)
	for _, want := range []string{"link.txt same", "real/loop error", "dirlink/f.txt same"} {
		if !slices.Contains(got, want) {
			t.Errorf("follow: missing %q in %v", want, got)
		}
	}

	tg := run(t, left, right, Options{Method: Content, Symlinks: LinkTarget})
	got = statuses(tg)
	for _, want := range []string{"dirlink same", "real/loop left-only"} {
		if !slices.Contains(got, want) {
			t.Errorf("target: missing %q in %v", want, got)
		}
	}
	// link.txt is a link on the left but a file on the right: two entries.
	if !slices.Contains(got, "link.txt left-only") || !slices.Contains(got, "link.txt~2 right-only") {
		t.Errorf("target: link vs file: %v", got)
	}

	sk := run(t, left, right, Options{Method: Content, Symlinks: SkipLinks})
	got = statuses(sk)
	if slices.ContainsFunc(got, func(s string) bool { return strings.Contains(s, "loop") || strings.HasPrefix(s, "dirlink") }) {
		t.Errorf("skip: %v", got)
	}
	if !slices.Contains(got, "link.txt right-only") {
		t.Errorf("skip: %v", got)
	}
}

func TestCaseNames(t *testing.T) {
	if caseInsensitive(t.TempDir()) {
		// Both names can't coexist here; still check pairing ignores case.
		left, right := pair(t, map[string]string{"README": "x"}, map[string]string{"readme": "x"})
		eq(t, statuses(run(t, left, right, Options{CaseNames: "on"})), []string{"README same"})
		eq(t, statuses(run(t, left, right, Options{CaseNames: "auto"})), []string{"README same"})
		return
	}
	left, right := pair(t, map[string]string{"README": "x", "a": "x", "A": "x"}, map[string]string{"readme": "x", "A": "x"})
	eq(t, statuses(run(t, left, right, Options{CaseNames: "on"})), []string{"A same", "a left-only", "README same"})
	eq(t, statuses(run(t, left, right, Options{CaseNames: "off"})), []string{"A same", "a left-only", "README left-only", "readme right-only"})
}

func TestAlignWith(t *testing.T) {
	left, right := pair(t, map[string]string{"d/foo_v1.txt": "x", "d/bar.txt": "b"}, map[string]string{"d/foo_v2.txt": "x", "d/bar.txt": "b"})
	res := run(t, left, right, Options{Method: Content, Align: []Pair{{Left: "d/foo_v1.txt", Right: "d/foo_v2.txt"}}})
	eq(t, statuses(res), []string{"d same", "d/bar.txt same", "d/foo_v1.txt same aligned"})
	e := res.Find("d/foo_v1.txt")
	if e.Right.Path != "d/foo_v2.txt" {
		t.Errorf("right path %q", e.Right.Path)
	}
}

func TestFlatten(t *testing.T) {
	left, right := pair(t,
		map[string]string{"a/x.txt": "1", "b/y.txt": "2", "same/z.txt": "3", "dup/x.txt": "1"},
		map[string]string{"moved/y.txt": "2", "same/z.txt": "3", "a/x.txt": "1", "only.txt": "o"})
	res := run(t, left, right, Options{Method: Content, Flatten: true})
	var got []string
	for _, e := range res.Root.Children {
		lp, rp := "-", "-"
		if e.Left != nil {
			lp = e.Left.Path
		}
		if e.Right != nil {
			rp = e.Right.Path
		}
		got = append(got, lp+" | "+rp+" "+string(e.Status))
	}
	eq(t, got, []string{
		"-" + " | only.txt right-only",
		"a/x.txt | a/x.txt same",
		"dup/x.txt | - left-only",
		"b/y.txt | moved/y.txt same",
		"same/z.txt | same/z.txt same",
	})
}

func TestCancel(t *testing.T) {
	left, right := pair(t, map[string]string{"a/b": "x"}, map[string]string{"a/b": "y"})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Compare(ctx, left, right, Options{}, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("err %v", err)
	}
}

func TestMissingRoot(t *testing.T) {
	dir := t.TempDir()
	if _, err := Compare(context.Background(), dir, filepath.Join(dir, "nope"), Options{}, nil); err == nil {
		t.Fatal("no error for a missing folder")
	}
}

func TestProgress(t *testing.T) {
	left, right := pair(t, map[string]string{"a": "1", "b/c": "2"}, map[string]string{"a": "1", "b/c": "3"})
	var phases []string
	var mu = make(chan struct{}, 1)
	_, err := Compare(context.Background(), left, right, Options{Method: Content, CaseNames: "off"}, func(p Progress) {
		mu <- struct{}{}
		phases = append(phases, p.Phase)
		<-mu
	})
	must(t, err)
	if !slices.Contains(phases, "scan") || !slices.Contains(phases, "compare") {
		t.Errorf("phases %v", phases)
	}
}

func TestCopyApplyRescan(t *testing.T) {
	left, right := pair(t,
		map[string]string{"new/deep/a.txt": "A", "new/empty/": "", "changed.txt": "new", "keep.txt": "k"},
		map[string]string{"changed.txt": "old", "keep.txt": "k"})
	setTime(t, filepath.Join(left, "changed.txt"), base.Add(time.Hour))
	res := run(t, left, right, Options{Method: Content})
	plan := res.PlanCopy([]string{"new", "changed.txt"}, Left)
	var got []string
	for _, a := range plan {
		got = append(got, string(a.Kind)+" "+a.Rel)
	}
	sort.Strings(got)
	eq(t, got, []string{"copy changed.txt", "copy new/deep/a.txt", "mkdir new/empty"})
	out := Apply(context.Background(), plan, ApplyOptions{PreserveTimes: true}, nil)
	for _, o := range out {
		if o.Err != "" {
			t.Fatalf("%s: %s", o.Action.Rel, o.Err)
		}
	}
	if s := Summarize(out); s.Copied != 2 || s.Created != 1 || s.Bytes != 4 {
		t.Errorf("summary %+v", s)
	}
	b, _ := os.ReadFile(filepath.Join(right, "changed.txt"))
	if string(b) != "new" {
		t.Errorf("changed.txt = %q", b)
	}
	if fi, _ := os.Stat(filepath.Join(right, "changed.txt")); !fi.ModTime().Equal(base.Add(time.Hour)) {
		t.Errorf("time not preserved: %v", fi.ModTime())
	}
	var keys []string
	for _, a := range plan {
		keys = append(keys, a.Key)
	}
	must(t, res.Rescan(context.Background(), keys, nil))
	eq(t, statuses(res), []string{
		"new same", "new/deep same", "new/deep/a.txt same", "new/empty same",
		"changed.txt same", "keep.txt same",
	})
	if res.Root.Status != Same || res.Root.Counts.Same != 3 {
		t.Errorf("root %s %+v", res.Root.Status, res.Root.Counts)
	}
	if res.Find("new").Right == nil {
		t.Error("new: right item not refreshed")
	}
	// A temp file must not be left behind.
	list, _ := os.ReadDir(right)
	for _, f := range list {
		if strings.Contains(f.Name(), "gocompare-tmp") {
			t.Errorf("left %s behind", f.Name())
		}
	}
}

func TestCopyRefusesNewTarget(t *testing.T) {
	left, right := pair(t, map[string]string{"a": "1"}, map[string]string{})
	res := run(t, left, right, Options{})
	plan := res.PlanCopy([]string{"a"}, Left)
	tree(t, right, map[string]string{"a": "appeared"})
	out := Apply(context.Background(), plan, ApplyOptions{}, nil)
	if out[0].Err == "" {
		t.Fatal("overwrote a file that appeared after planning")
	}
}

func TestDeleteRenameMakeTouch(t *testing.T) {
	left, right := pair(t, map[string]string{"d/f.txt": "x", "g.txt": "g", "h.txt": "h"}, map[string]string{"d/f.txt": "x", "g.txt": "g", "h.txt": "h"})
	var trashed []string
	old := trash
	trash = func(p string) error { trashed = append(trashed, p); return os.RemoveAll(p) }
	defer func() { trash = old }()

	res := run(t, left, right, Options{Method: Content})
	plan := res.PlanDelete([]string{"d", "g.txt"}, Right)
	if len(plan) != 2 || !plan[0].Dir {
		t.Fatalf("plan %+v", plan)
	}
	out := Apply(context.Background(), plan, ApplyOptions{Trash: true}, nil)
	if s := Summarize(out); s.Deleted != 2 || s.Errors != 0 {
		t.Fatalf("summary %+v %+v", s, out)
	}
	if len(trashed) != 2 {
		t.Errorf("trashed %v", trashed)
	}
	must(t, res.Rescan(context.Background(), []string{"d", "g.txt"}, nil))
	eq(t, statuses(res), []string{"d left-only", "d/f.txt left-only", "g.txt left-only", "h.txt same"})
	// Deleting an item's last side removes the entry.
	Apply(context.Background(), res.PlanDelete([]string{"g.txt"}, Left), ApplyOptions{}, nil)
	must(t, res.Rescan(context.Background(), []string{"g.txt"}, nil))
	eq(t, statuses(res), []string{"d left-only", "d/f.txt left-only", "h.txt same"})
	tree(t, left, map[string]string{"g.txt": "g"})

	must(t, Rename(filepath.Join(left, "h.txt"), "i.txt"))
	if err := Rename(filepath.Join(left, "g.txt"), "i.txt"); err == nil {
		t.Error("rename over an existing file")
	}
	if err := Rename(filepath.Join(left, "g.txt"), "a/b"); err == nil {
		t.Error("rename with a slash")
	}
	must(t, MakeDir(filepath.Join(right, "new")))
	must(t, Touch(filepath.Join(right, "h.txt"), base.Add(-time.Hour)))
	must(t, res.Rescan(context.Background(), []string{""}, nil))
	eq(t, statuses(res), []string{"d left-only", "d/f.txt left-only", "new right-only", "g.txt left-only", "h.txt right-only", "i.txt left-only"})
}

func syncCase(t *testing.T) (string, string) {
	left, right := pair(t,
		map[string]string{"both.txt": "same", "lnew.txt": "L", "rnew.txt": "L", "tie.txt": "L", "lonly.txt": "l", "ldir/a.txt": "a", "lempty/": ""},
		map[string]string{"both.txt": "same", "lnew.txt": "R", "rnew.txt": "R", "tie.txt": "R", "ronly.txt": "r", "rdir/b.txt": "b", "rdir/sub/": ""})
	setTime(t, filepath.Join(left, "lnew.txt"), base.Add(time.Hour))
	setTime(t, filepath.Join(right, "rnew.txt"), base.Add(time.Hour))
	return left, right
}

func describePlan(p SyncPlan) []string {
	var out []string
	for _, a := range p.Actions {
		out = append(out, string(a.Kind)+" "+string(a.Side)+" "+a.Rel)
	}
	for _, s := range p.Skipped {
		out = append(out, "skip "+s.Path)
	}
	sort.Strings(out)
	return out
}

func TestPlanSync(t *testing.T) {
	left, right := syncCase(t)
	res := run(t, left, right, Options{Method: Content})
	cases := map[SyncMode][]string{
		UpdateRight: {"copy right ldir/a.txt", "copy right lnew.txt", "copy right lonly.txt", "skip rnew.txt", "skip tie.txt"},
		UpdateLeft:  {"copy left rdir/b.txt", "copy left rnew.txt", "copy left ronly.txt", "skip lnew.txt", "skip tie.txt"},
		UpdateBoth:  {"copy left rdir/b.txt", "copy left rnew.txt", "copy left ronly.txt", "copy right ldir/a.txt", "copy right lnew.txt", "copy right lonly.txt", "skip tie.txt"},
		MirrorRight: {"copy right ldir/a.txt", "copy right lnew.txt", "copy right lonly.txt", "copy right rnew.txt", "copy right tie.txt", "delete right rdir/b.txt", "delete right ronly.txt", "rmdir right rdir", "rmdir right rdir/sub"},
		MirrorLeft:  {"copy left rdir/b.txt", "copy left rnew.txt", "copy left ronly.txt", "copy left lnew.txt", "copy left tie.txt", "delete left ldir/a.txt", "delete left lonly.txt", "rmdir left ldir", "rmdir left lempty"},
	}
	for mode, want := range cases {
		sort.Strings(want)
		eq(t, describePlan(res.PlanSync(mode, SyncOptions{})), want)
	}
	withEmpty := describePlan(res.PlanSync(UpdateBoth, SyncOptions{CopyEmptyFolders: true}))
	for _, w := range []string{"mkdir right lempty", "mkdir left rdir/sub"} {
		if !slices.Contains(withEmpty, w) {
			t.Errorf("copy empty folders: missing %q in %v", w, withEmpty)
		}
	}
}

func TestMirrorApply(t *testing.T) {
	left, right := syncCase(t)
	res := run(t, left, right, Options{Method: Content})
	plan := res.PlanSync(MirrorRight, SyncOptions{CopyEmptyFolders: true})
	out := Apply(context.Background(), plan.Actions, ApplyOptions{PreserveTimes: true}, nil)
	for _, o := range out {
		if o.Err != "" {
			t.Errorf("%s %s: %s", o.Action.Kind, o.Action.Rel, o.Err)
		}
	}
	again := run(t, left, right, Options{Method: Content})
	if again.Root.Status != Same {
		t.Errorf("after mirror: %v", statuses(again))
	}
	var log strings.Builder
	must(t, WriteLog(&log, "Mirror", time.Now(), out))
	if !strings.Contains(log.String(), "0 errors") {
		t.Errorf("log:\n%s", log.String())
	}
}

func TestRmdirKeepsHiddenItems(t *testing.T) {
	left, right := pair(t, map[string]string{}, map[string]string{"d/x.txt": "x", "d/.DS_Store": "junk"})
	res := run(t, left, right, Options{Exclude: []string{".DS_Store"}})
	plan := res.PlanSync(MirrorRight, SyncOptions{})
	out := Apply(context.Background(), plan.Actions, ApplyOptions{}, nil)
	s := Summarize(out)
	if s.Deleted != 1 || s.Skipped != 1 || s.Errors != 0 {
		t.Errorf("summary %+v", s)
	}
	if _, err := os.Stat(filepath.Join(right, "d", ".DS_Store")); err != nil {
		t.Error("excluded file was deleted")
	}
}

func TestPlanCopyTo(t *testing.T) {
	left, right := pair(t, map[string]string{"d/a.txt": "a", "d/e/": ""}, map[string]string{})
	res := run(t, left, right, Options{})
	dest := t.TempDir()
	plan := res.PlanCopyTo([]string{"d"}, Left, dest)
	out := Apply(context.Background(), plan, ApplyOptions{}, nil)
	if s := Summarize(out); s.Copied != 1 || s.Created != 1 {
		t.Fatalf("summary %+v", s)
	}
	if _, err := os.Stat(filepath.Join(dest, "d", "a.txt")); err != nil {
		t.Error(err)
	}
	if plan[0].Side != "" {
		t.Errorf("side %q for a folder outside the comparison", plan[0].Side)
	}
}

func TestXDGTrash(t *testing.T) {
	dir := t.TempDir()
	trashDir := filepath.Join(dir, "Trash")
	for range 2 {
		f := filepath.Join(dir, "a file.txt")
		must(t, os.WriteFile(f, []byte("x"), 0o644))
		must(t, xdgTrash(trashDir, f))
		if _, err := os.Stat(f); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("file still there")
		}
	}
	for _, p := range []string{"files/a file.txt", "files/a file.2.txt", "info/a file.txt.trashinfo", "info/a file.2.txt.trashinfo"} {
		if _, err := os.Stat(filepath.Join(trashDir, p)); err != nil {
			t.Error(err)
		}
	}
	info, _ := os.ReadFile(filepath.Join(trashDir, "info", "a file.txt.trashinfo"))
	if !strings.Contains(string(info), "Path="+filepath.ToSlash(dir)) || !strings.Contains(string(info), "a%20file.txt") {
		t.Errorf("trashinfo:\n%s", info)
	}
}

// BenchmarkCompareTree: 20k files in 200 folders, content compare.
func BenchmarkCompareTree(b *testing.B) {
	dir := b.TempDir()
	left, right := filepath.Join(dir, "L"), filepath.Join(dir, "R")
	for i := 0; i < 20_000; i++ {
		rel := filepath.Join(fmt.Sprintf("d%03d", i%200), fmt.Sprintf("f%05d.txt", i))
		body := []byte(strings.Repeat(fmt.Sprintf("line %d\n", i), 20))
		for _, root := range []string{left, right} {
			p := filepath.Join(root, rel)
			os.MkdirAll(filepath.Dir(p), 0o755)
			if root == right && i%50 == 0 {
				body = append([]byte("changed\n"), body...)
			}
			os.WriteFile(p, body, 0o644)
		}
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := Compare(context.Background(), left, right, Options{Method: Content, CaseNames: "off"}, nil); err != nil {
			b.Fatal(err)
		}
	}
}
