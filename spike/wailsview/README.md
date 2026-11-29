# Phase 0.5 spike: Wails + CodeMirror aligned view

This is throwaway code. It answers one question before Phase 1–3 commit to
the stack: **can two CodeMirror 6 panes render Go-computed aligned rows, with
filler rows and synced scrolling, without putting fake blank lines in the
documents?**

How it works (see `frontend/src/main.js` and `frontend/src/align.js`):

- Go (`app.go`) diffs with `compare/internal/diff` and sends a compact
  payload: each side's lines once, plus `[kind, leftNum, rightNum]` per row.
- Each pane's document holds only its own real lines. Gaps are CodeMirror
  block-widget decorations exactly *N × 20px* tall (hatched).
- So every aligned row is one line-height on both sides, both panes have the
  same scroll height, and synced scrolling is just copying `scrollTop`.

## Run it

Needs network access the first time, and must run outside the Claude sandbox.

```sh
# 1. Wails CLI. It must match the library version in go.mod (v2.12.0, the
#    newest release that supports Go 1.24). GOTOOLCHAIN=local makes go fail
#    instead of silently downloading a newer Go.
GOTOOLCHAIN=local go install github.com/wailsapp/wails/v2/cmd/wails@v2.12.0
wails doctor                      # checks Xcode CLT, npm, etc.

# 2. Go deps for this module
cd spike/wailsview
GOTOOLCHAIN=local go mod tidy

# 3. Dev mode (hot reload), or a real build
wails dev
wails build && ./build/bin/gocompare-spike.app/Contents/MacOS/gocompare-spike \
    ../../cmd/gocompare/testdata/left.txt ../../cmd/gocompare/testdata/right.txt
```

Frontend-only checks (no Wails needed):

```sh
cd frontend && npm install
npm test        # alignment invariant: lines + filler == rows, per side
npm run dev     # browser mode; loads public/sample.json if present
```

`public/sample.json` is git-ignored. Regenerate it from any file pair with
`bin/gocompare diff --json left right > spike/wailsview/frontend/public/sample.json`.

## What to verify by hand

The status bar shows `scroll heights L/R ✓ equal`. That number is the
automatic check. The rest needs eyes:

1. **Alignment.** The "Gibberish / 3 vs 5" rows at the top line up, and the
   hatched filler blocks sit opposite left-only (blue) and right-only (green)
   rows.
2. **Synced scrolling.** Scroll with the trackpad in *either* pane, drag
   either scrollbar, and use Page Up/Down. Line numbers on both sides should
   stay level with no visible lag or jitter. Check the bottom of the file
   lines up too.
3. **Horizontal scroll.** Row ~15 is a long line. Scroll it sideways and the
   other pane should follow.
4. **Next/Prev diff.** F7/F8 or the buttons. The status bar shows "diff k of N",
   and both panes jump together.
5. **Scale.** Click *Sample 100k*. Note `Go diff`, `bridge`, `payload` and
   `render` in the status bar, then scroll fast from top to bottom. Is it
   acceptable? (This is Risk 3 in Plan.md: bridge data volume.)
6. **Real files.** Paste two paths into the inputs and click Compare.
7. **Dark mode.** Toggle macOS appearance. Colors and hatching should stay
   readable.

Record the outcome (and the 100k numbers) in Plan.md under Phase 0.5, then
decide: keep Wails + CodeMirror, or revisit before Phase 1.

## Known spike limitations (by design)

- Read-only. Editing and re-diff are Phase 3.8.
- No overview map, line details pane or intra-line highlights (Phase 3).
- The fixed 20px line height means word wrap is off (Phase 3.11 will need
  per-row height sync).
