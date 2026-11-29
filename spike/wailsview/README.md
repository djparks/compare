# Phase 0.5 spike: Wails + CodeMirror aligned view

Throwaway code. It answers one question before the real GUI is built: **can
two CodeMirror panes show Go-computed aligned rows, with filler rows and
synced scrolling?**

Already done and tested: the Go code compiles with Wails v2.12.0, the
frontend builds, and the alignment math passes its tests (`npm test`).
What's left is **looking at it running**.

## Step 1: Start the app (you)

You've already installed Wails and run `GOTOOLCHAIN=local go mod tidy`. In a
terminal, from the repo root:

```sh
cd spike/wailsview
wails dev
```

A window opens showing two panes with a generated sample. Leave `wails dev`
running for Step 2.

> If it fails to link with `Undefined symbols: "_OBJC_CLASS_$_UTType"`, make
> sure `link_darwin.go` is present. It works around a Wails v2.12.0 bug on
> newer macOS.

## Step 2: Check it (you, or me)

**Option A: let Claude check it.** While `wails dev` is running, the same app
is also served at <http://localhost:34115>, with the Go side working. If the
[Claude in Chrome](https://claude.ai/chrome) extension is installed and
connected, Claude can open that page and run checks 1–5 below by itself.
That covers everything except checks 6 and 7, which need the real window.

**Option B: check it yourself** (about 5 minutes). In the app window:

| # | Do this | Pass if |
|---|---|---|
| 1 | Look at the top rows | Left `3` sits opposite right `5`, highlighted. Hatched filler blocks sit opposite blue (left-only) and green (right-only) rows. |
| 2 | Look at the status bar | It says `scroll heights …/… ✓ equal` |
| 3 | Press F8 a few times, then F7 | Both panes jump to the same difference together. The status bar shows "diff k of N". |
| 4 | Scroll sideways on row ~15 (the long line) | The other pane scrolls sideways too |
| 5 | Click **Sample 100k**, then drag the scrollbar top to bottom | It loads in a reasonable time and scrolls smoothly. Note the numbers in the status bar. |
| 6 | Scroll with the trackpad in the **left** pane, then the **right** pane | Line numbers stay level on both sides, with no lag or jitter |
| 7 | Switch macOS to dark mode (System Settings → Appearance) | Colors and hatching are still readable |

## Step 3: Record the result

Fill in the blanks under **Phase 0 → Status** in `Plan.md` (verdict, the
100k numbers from the status bar, and how scrolling felt). Or tell Claude
what you saw and it will fill them in.

---

## Reference

**Other ways to run it**

```sh
wails build    # builds build/bin/gocompare-spike.app
./build/bin/gocompare-spike.app/Contents/MacOS/gocompare-spike left.txt right.txt   # compare real files
```

From the repo root, `make spike` and `make spike-build` do the same.

**Frontend-only (no Wails)**: `cd frontend && npm install && npm test`.

**How it works**: Go (`app.go`) diffs the files and sends each side's lines
plus one `[kind, leftLine, rightLine]` triple per row. Each pane holds only
its own real lines. The gaps are hatched blocks exactly N × 20px tall, so
both panes are the same height and synced scrolling just copies the scroll
position (`frontend/src/main.js`, `frontend/src/align.js`).

**Known limitations (by design)**: read-only, no overview map or
character-level highlights, and no word wrap. These come in Phase 3.
