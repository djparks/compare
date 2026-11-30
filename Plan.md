# Plan: A Beyond Compare-Style Diff Tool in Go

This plan is based on general knowledge of Beyond Compare (BC) 4/5 and the Go ecosystem, plus a quick check of Scooter Software's feature pages. Check library versions and APIs before you commit to them.

Tags used in this revision:
- *(new)*: added in review
- *(moved)*: relocated from another phase
- *(split)*: one step broken into several smaller ones

## Review Notes

### Structural changes

- **Added Phase 0 (skeleton and headless CLI).** The diff engine is easier to verify from the command line, for example by printing a unified diff, before any GUI exists. It also gives you `git difftool`-style use early.
- **Moved the UI items out of Phase 1.** Tabs, drag and drop, and the home screen now live in a new "App Shell" phase. Phase 1 is now pure, testable engine code.
- **Added the anchor/region data model to Phase 1.** The old "Main risk" note said to settle it in Phase 1, but Phase 1 had no step for it.
- **Moved virtualization and large-file handling earlier.** If the file view isn't built around virtualized rows from day one, Phase 8 becomes a rewrite.
- **Moved binary detection to Phase 1.** The engine has to refuse, or reroute, binary files before the text view ever sees them. The hex view stays later.
- **Split the folder compare phase** into a headless scan/compare engine and a UI. The engine can be tested without a GUI.
- **Split manual editing (old 2.5)** into buffer, undo, re-diff, and save steps. It was the largest single step in the plan.

### Beyond Compare features the original plan was missing

| BC feature | Where it is now |
|---|---|
| Important vs. unimportant differences (grammar rules such as comments and whitespace are shown but de-emphasized) | Phase 7 |
| Per-file-type rules / "file formats" (`*.go` → Go rules, `*.csv` → table) | Phase 7 |
| Replacements (treat `foo` as equal to `bar`) | Phase 7 |
| Line details pane (the current line pair stacked with char-level highlights) | Phase 3 |
| Show all / differences only / context (± N lines) view filter | Phase 3 |
| Swap sides, refresh (F5), read-only toggle | Phase 3 |
| Folder Sync (update left/right, mirror, preview before apply) | Phase 6 |
| Timestamp tolerance (2 s for FAT, ignore whole-hour DST/time-zone offsets) | Phase 5 |
| Align With in **folder** compare (pair differently named files) | Phase 5 |
| Flatten folders / ignore folder structure | Phase 5 |
| Compare reports (HTML, text, patch) | Phase 9 |
| Text Merge (3-way with conflict resolution) | Phase 9, BC Pro feature |
| Table compare (CSV/TSV with key columns), image compare | Phase 9 |
| Clipboard compare | Phase 9 |
| Shell integration ("Select left side for compare") | Phase 9 |
| Scripting / automation | Phase 9 |
| Remote sources (FTP/SFTP, cloud) | Phase 9, low priority |
| Auto-saved sessions (BC remembers unsaved sessions) | Phase 8 |

### Things to verify

- **"Isolate" (Phase 4), confirmed from BC screenshots.** Isolate is the opposite of Align With. It **breaks an incorrect pairing**. In the example, left `3` was paired against right `5` as one "changed" row. After Isolate on left `3`, the view shows two rows instead: left `3` as left-only with a hatched filler on the right, then right `5` as right-only with a filler on the left. It is a per-line constraint that says "never pair this line with anything", not a region with its own sub-diff.
- **Wails version:** Wails v2 is stable. v3 has been in alpha/beta for a long time. Pick one deliberately.
- **Editor component:** CodeMirror 6 (`@codemirror/merge`) and Monaco (`DiffEditor`) both include their own diff engines. Use them as **renderers** fed by your Go engine. If you use their built-in diff, Align With, Isolate, and ignore rules will fight the component. Rendering filler rows for alignment is easier in CodeMirror, through block widgets, than in Monaco, through view zones. Prototype this before committing (see Phase 0.5).

## Recommended Stack

- **GUI:** I recommend **Wails** with CodeMirror 6. It is the fastest route to a good editor and synced scrolling. Fyne is pure Go but weak at custom text editing. Gio gives full rendering control, at the cost of a lot more work.
- **Diff:** Write your own **Myers** implementation, then add **histogram or patience** diff as an option. Git uses these because they produce more readable hunks on code. `sergi/go-diff` is character-oriented (diff-match-patch) and awkward for line diffs. Use the line pass first, then a word or character pass inside changed lines. *(new)*
- **Encodings:** `golang.org/x/text/encoding` (UTF-16 and legacy code pages) plus BOM sniffing. *(new)*
- **Persistence:** JSON session files under `os.UserConfigDir()`.
- **File watching:** `fsnotify`.
- **Hashing (folder compare):** `crypto/sha256`, or `xxhash` for speed. Prefer a direct byte comparison when only two files are involved. *(new)*
- **Testing:** Go's `testing` package with golden files, plus fuzz tests (`go test -fuzz`) for the diff engine. *(new)*

## Suggested Layout

```
/cmd/gocompare        main entry (GUI + CLI subcommands)
/internal/diff        line/word diff, alignment, anchors, moves
/internal/textio      load/save, encoding + line-ending detection, binary sniffing   (new)
/internal/rules       compare options, ignore rules, replacements, file-type rules    (new)
/internal/fsx         folder walking, compare, copy, sync
/internal/session     save/load sessions, schema migrations
/internal/editor      buffer, undo/redo, save
/internal/report      unified diff / HTML report output                               (new)
/internal/ui          Wails bindings (Go side)
/frontend             Wails web frontend (CodeMirror)                                 (new)
/testdata
```

## Phase 0: Skeleton and Headless CLI *(new)*

1. Create the Go module (done: Go 1.24.13), the `cmd/gocompare` entry point, and a Makefile or Taskfile.
2. Set up CI: `go vet`, `staticcheck` or `golangci-lint`, and `go test -race`.
3. Add `gocompare diff left right` to print a unified diff to stdout, with an exit code of 0 for identical files, 1 for differences, and 2 for errors. This drives engine development before any UI exists.
4. Add `gocompare diff --json` to dump `[]AlignedRow`. It's useful for golden tests and for debugging the UI later.
5. **Spike:** build a throwaway Wails + CodeMirror page that renders two panes from Go-supplied aligned rows, with filler rows and synced scrolling. This settles the riskiest UI question early.

**Status (2026-11-29):**
- Steps 1–4 are done. See `Makefile`, `.github/workflows/ci.yml` and `cmd/gocompare`. Unified output matches `diff -u` / `diff -U0` byte for byte on the fixtures.
- Step 5 is built in `spike/wailsview` and its alignment logic is unit-tested (`npm test`), but it still needs a manual run. Use the checklist in `spike/wailsview/README.md`.
- **Results (2026-11-29, checks 1–5 run by Claude in Chrome against `wails dev`):**
  - **Verdict: approach works.** CodeMirror block-widget fillers keep both panes exactly the same height (2k sample: 41608/41608 px; 100k: 2073628/2073628 px). Left-only and right-only blocks align, and so do the rows after them.
  - **Bug found and fixed:** the scroll-sync guard was timing-based, so repeated F8 presses got undone by delayed echo scroll events. It's now value-based (`setScroll` in `main.js`). After the fix, 20 rapid alternating scrolls settled correctly, and horizontal scrolling clamps cleanly when one side's lines are shorter.
  - **100k sample** (103,681 rows, 3,633 diffs): Go diff 2,000 ms under `wails dev` (an unoptimized debug build; the optimized CLI does the same files in 0.23 s end to end). Bridge ~350 ms on top of the diff for a **12 MB payload**. Render 68 ms. Scrolling top to bottom in 200 steps averaged 18 ms per step, worst 32 ms.
  - **Takeaways for later phases:**
    - Risk 3 is real but not blocking: 12 MB per 100k lines is fine for now. Use viewport-windowed rows if files get bigger.
    - Re-measure the diff time with `wails build`.
    - The O(D²)-memory Myers should become linear-space in Phase 1.
  - **Pairing observation:** in the 2k sample, in-order pairing matched left `97 … lazy dog` with right `100 … sleepy dog`, when `100 … lazy dog` ↔ `100 … sleepy dog` is clearly better. This is exactly the case for similarity pairing (Phase 7.2) and Isolate (Phase 4).
  - **Native window checks (run by the user):** check 6, trackpad scrolling in each pane: passed. Check 7, dark mode: passed.
  - **Decision: Wails v2.12.0 + CodeMirror 6 is confirmed as the GUI stack.** Phase 0 is complete.
- **Decision (2026-11-29): stay on Go 1.24 and pin Wails v2.12.0.** It is the newest release that supports Go 1.24 (v2.13–v2.17.0 need Go 1.25, and v2.17.1 needs Go 1.26). Keep this pin when the GUI joins the main module in Phase 2. Revisit when the project moves to a newer Go version.

## Phase 1: Core Engine (Priority)

1. Define the data model: `Line`, `Hunk`, `DiffResult`, and `AlignedRow {Left *Line, Right *Line, Kind}`. Kinds are same, changed, left-only, and right-only.
2. Define the **constraint model** now, even though the UI comes in Phase 4. The diff entry point takes these as input: `Diff(left, right, opts, constraints)`. *(new)*
   - `Anchor{LeftLine, RightLine}` (Align With) forces two lines onto the same row.
   - `Isolation{Side, LineRange}` (Isolate) forces lines to never be paired, so they always render as left-only or right-only rows.
3. **Text loading** *(split from old 1.2)*:
   1. Detect the BOM and encoding (UTF-8, UTF-16 LE/BE, with a fallback to a configurable legacy encoding).
   2. Detect the line ending per file (LF, CRLF, CR, or mixed), and keep it so saving round-trips the file unchanged.
   3. Detect binary files (NUL bytes or invalid UTF-8 ratio in the first 8 KB) and return a typed error so the caller can route to a binary/hex compare. *(moved from Phase 7)*
4. Implement line diff with Myers, working on normalized line keys (hashed or interned) rather than raw strings.
5. Add histogram or patience diff as an alternative algorithm behind the same interface. *(new)*
6. Implement intra-line diff (word or character) for changed rows. Cap the work on very long lines.
7. Build the aligned-row generator. It pads the shorter side with blank filler rows so left and right stay in step. This is the basis for matched scrolling.
8. Pair changed lines inside a hunk. When a hunk has 3 deletions and 2 additions, decide which lines sit opposite each other. Start simple by pairing in order. Phase 7 adds similarity scoring. *(new)*
   - Isolated lines are skipped by the pairing step. Emit them as unpaired rows, with left-only rows before right-only rows, as BC does. This step is where Isolate is implemented, so build it with that hook from the start.
9. Add compare options: ignore whitespace (leading, trailing, all), ignore case, ignore blank lines, and ignore line endings. Implement these as a normalization step that produces the comparison key, while the original text is kept for display.
10. Add unit tests with fixtures, golden files, a fuzz test (diff → apply → must reproduce the right side), and benchmarks on 10 MB / 1 M-line files.

**Status:**
- **1.2 done (2026-11-29).** `diff.Constraints{Anchors, Isolations}` with `Validate`, `LinesWith` and `AlignWith` in `internal/diff/constraints.go`. CLI: `gocompare diff -align L:R -isolate left:N[-M]`.
  - Tested: the BC Isolate example, isolation inside a larger run, anchors on equal and changed pairs, no pairing across anchors, all validation errors, and 3,000 random constrained cases.
  - Isolating an *equal* line unpairs it too (see open question 4.5.3).
- **1.4 done (2026-11-29).** Linear-space Myers (middle-snake bisection) replaces the O(D²)-memory version. Many-diffs 100k benchmark: 464 MB → 17.6 MB at the same speed. Minimality is verified against an LCS reference.
- **1.7 and 1.8 done** as part of Phase 0 and 1.2. Pairing is order-preserving and pluggable (`pairInOrder`), ready for Phase 7.
- **1.3 done (2026-11-29).** `internal/textio` handles:
  - encodings: BOM detection (UTF-8 and UTF-16 LE/BE), BOM-less UTF-16 sniffing, and a configurable legacy fallback (Windows-1252 by default, or ISO-8859-1);
  - per-line endings (LF/CRLF/CR/none) and binary detection;
  - `File.Encode()`, which saves files back byte for byte (tested for every encoding, and every byte value in the legacy ones).
  - Notes:
    - Windows-1252 uses our own table, because x/text maps its 5 undefined bytes to U+FFFD, which would corrupt files on save.
    - Binary is reported as `File.Binary` rather than a typed error, because callers need the bytes for a binary compare.
    - Uses `golang.org/x/text` v0.22.0, the only cached version that supports Go 1.24. **v0.34.0 is the newest that supports Go 1.24**; upgrade with `GOTOOLCHAIN=local go get golang.org/x/text@v0.34.0`.
- **1.9 done (2026-11-29).** `internal/rules` turns `Options` into comparison keys: ignore case (Unicode folding), leading/trailing/changed/all whitespace, blank lines, and line endings. CLI flags follow GNU diff: `-i -b -w -B -Z`, plus `-ignore-leading-space` and `-ignore-eol`.
  - **Blank lines** are handled as *skippable* lines (`diff.Input.Skip`): matching ignores them, they're woven back in as `Minor` ops, and they never pair with real lines.
  - **Unimportant rows:** `AlignedRow.Unimportant` marks ignored differences (same rows whose text differs, and skipped blank lines), ready for the Phase 3 "Minor" toggle.
  - **Deliberate differences from `diff`:** `-B` ignores blank lines while matching, which is BC behavior. macOS `diff -B` only hides hunks made entirely of blank-line changes. Every output still applies cleanly with `patch`.
  - **Limitation:** unified output can't represent bare-CR line endings, because patch splits on LF only. Hunks touching CR-terminated lines won't apply. LF and CRLF files are fine.
- **1.1 done (2026-11-29).** `diff.Hunk` and `diff.Hunks(rows)` group differing rows for "diff 3 of 17" navigation. A hunk is `Unimportant` when every row in it is, so the Minor toggle can skip it. The "DiffResult" is the trio ops / rows / hunks, plus `rules.SameContent` for "identical?".
- **1.5 done (2026-11-29).** Histogram diff (`diff.Histogram`, after JGit), with a Myers fallback for regions without a rare common line. CLI: `-diff-algorithm histogram`.
  - On the `-b` readability case it keeps `}` matched where Myers matched a blank line.
  - It isn't always minimal, so tests check correctness rather than minimality: random cases (including with constraints and skipped lines) and the fuzzer.
  - Its first version used Go maps per region and allocated 8.7 GB on the stress benchmark. Flat reusable arrays cut that to 180 MB and the time 20×.
- **1.6 done (2026-11-29).** `diff.Intraline` / `AddIntraline` fill `AlignedRow.LeftSpans/RightSpans` with the changed parts of each line, at word or char granularity (CLI: `-json -intraline word|char|none`).
  - Changes separated only by whitespace merge into one span.
  - Line pairs over 10 KB or 2,000 tokens are highlighted whole.
  - Spans are UTF-8 byte offsets; **the Phase 3 view must convert them to UTF-16 offsets for CodeMirror**.
  - Unimportant same rows get spans too, showing what was ignored.
- **1.10 done (2026-11-29).** `make bench-large` runs the whole pipeline on a 1M-line, 12 MB file:

  | Stage | 1% edits | ~20k change blocks |
  |---|---|---|
  | decode (per file) | 17 ms | 19 ms |
  | keys: exact / ignore case+space+blank | 17 / 144 ms | 18 / 170 ms |
  | diff: Myers | 536 ms | 4.8 s |
  | diff: histogram | 152 ms | 355 ms |
  | align + intra-line + hunks | 35 ms | 40 ms |

  With histogram, comparing two 1M-line files takes about 0.25–0.45 s in total.

**Phase 1 is complete (2026-11-29).** Notes for later phases:
- **Recommendation: make histogram the GUI default** (readability and speed). Keep Myers as the CLI default for `diff` compatibility.
- **Myers is slow on huge files with thousands of change blocks** (4.8 s at 1M lines / 20k blocks), because its cost grows with the edit distance. If that matters in practice, add GNU diff's "too expensive" heuristic, or split on unique-line anchors first.
- **Slider heuristic:** when a block can slide (e.g. which `}` an inserted function claims), neither algorithm picks the indentation-friendly position. Git's `--indent-heuristic` is the model. *Done 2026-11-30 (see Phase 7).*
- **Pairing:** in-order pairing still mismatches lines inside a hunk (e.g. `iota`→`theta-and-a-half` in the test fixtures). Phase 7.2 similarity pairing plugs into `pairInOrder`.
- **`rules` key generation with ignore options** is the slowest per-line step (144 ms per 1M lines, mostly Unicode case folding). Fine for now.

## Phase 2: App Shell *(new, items moved from Phase 1 and Phase 6)*

1. Build the main window with tabs, so several compares can be open at once. *(moved)*
2. Add a home screen listing new compare types (text, folder) and recent/saved sessions. *(moved)*
3. Add drag and drop of files and folders onto the home screen, a tab, or a single pane. *(moved)*
4. Add an open dialog with path history and a browse button per side.
5. Add command-line launch: `gocompare left right` opens the GUI and picks file or folder mode automatically. *(moved from Phase 6)*
6. Add a settings store (theme, font, default options) separate from sessions.

**Status: done (2026-11-29).** All checks passed, including the native-window ones.
- **Stack:** Svelte 5 + TypeScript (the user's choice), Vite, CodeMirror 6, Wails v2.12.0 in the main module.
  - Exact npm pins, each at least 2 weeks old.
  - `go.sum` hashes cross-checked against the sumdb-verified spike `go.sum`.
  - The spike (`spike/wailsview`) is removed; it's in git history at `03cc11c`.
- **Layout:**
  - `frontend/` holds the Svelte app plus `embed.go`. `dist/.gitkeep` lets Go build and test without Node.
  - `cmd/gocompare` holds `gui.go`, `wails.json` and `link_darwin.go`.
  - `internal/ui` holds the bound methods and the view model; `internal/settings` the settings and recent list.
- **What each step became:**
  1. **Tabs:** Home plus comparison tabs; close with ×, middle-click or ⌘W; switch with Ctrl+Tab. An already-open pair is focused, not duplicated.
  2. **Home:** new comparison and Recent (file names plus a shortened folder; reopen, remove, clear all). Saved *sessions* are still Phase 8; Recent records kind and paths.
  3. **Drag and drop** via Wails' native file drop. Two items anywhere compare them. One item on Home fills the next empty side; one on a pane replaces that side.
  4. **Path inputs** with history suggestions, native File…/Folder… dialogs, and Swap.
  5. **`gocompare`** with no arguments opens Home, `gocompare a b` opens the right tab type, and `gocompare diff …` stays headless. Finder's `-psn_` argument is ignored.
  6. **Settings** (`settings.json` in `os.UserConfigDir()/gocompare`, atomic writes, invalid values normalized, schema version 1): theme, code font, size, tab width, compare options, algorithm (**histogram default**), intra-line unit, fallback encoding. Saving re-applies the look and reloads open tabs.
- **The text tab already has part of Phase 3:** aligned panes, fillers, synced scrolling, intra-line highlights, muted unimportant rows, file info (encoding, line endings, lines, size, modified), Prev/Next (F7/F8, skipping ignored hunks), Swap, Reload (F5/⌘R, which also stops the web view from reloading). It's read-only.
- **Tests:**
  - Go: settings (including concurrency and corrupt files), ui view model (UTF-16 span conversion, Classify, Initial), and GUI routing.
  - Frontend: Vitest for alignment, tabs and formatting; `svelte-check` with zero warnings.
  - CI: new `frontend` and macOS `gui-build` jobs.
- **Verified in the running app by Claude (Chrome against `wails dev`):**
  - Compare, alignment, intra-line highlights with emoji, F7/F8, Swap.
  - Settings: theme, font size, and ignore case giving an unimportant row, all applied live and persisted.
  - Recent; reopening focuses the existing tab.
  - Folder tab, binary files, error toasts, ⌘W, F5 without a page reload.
  - 100k-line files with equal pane heights.
  - Fixed during review: long paths hid the file name; raw `stat` errors.
- **Verified by the user in the native window (2026-11-29):**
  - drag and drop from Finder: passed
  - File…/Folder… dialogs: passed
  - Ctrl+Tab: passed
  - `make gui` produces a working `.app`: passed
- **Notes:**
  - The sandbox can't run `wails build/dev` because Wails calls `sysctl`; the equivalent tagged `go build` works.
  - `wails.json` sets `reloaddirs: ../../internal` so `wails dev` rebuilds on changes there.
  - Timings in `wails dev` come from an unoptimized build: 1.5 s for 100k lines there, versus about 0.2 s optimized.

## Phase 3: File Compare View (Priority)

1. Build a side-by-side layout with line numbers, a gutter, and color-coded rows. **Virtualize rows from the start**, so only visible rows are rendered. *(moved from Phase 8)*
2. **Synced scrolling.** Both panes scroll from the same aligned-row index, so matching lines stay level. Synchronize horizontal scrolling too.
3. Add an overview map (thumbnail) that shows diff locations and can be clicked to jump. *(split from old 2.2)*
4. Add next and previous difference navigation (F7/F8 or similar) with a status bar showing "diff 3 of 17". Also add first and last difference.
5. **Line details pane:** show the current left and right lines stacked, with character-level highlights. This is one of the most-used BC features for long lines. *(new)*
6. **View filter:** show all, differences only, or differences with N lines of context. Collapse identical sections. *(new)*
7. **Copy left or right.** Provide per-hunk arrows in the gutter, plus "copy selected hunk" and "copy all" commands. Each copy is a single undo step.
8. **Manual editing** *(split from old 2.5)*:
   1. Build an editable buffer per side (a piece table or rope if needed for large files).
   2. Add undo/redo per side, covering both typing and copy-hunk operations.
   3. Re-diff after edits with a debounce of about 300 ms. Start with a full re-diff and keep the view position stable. Make it incremental only if benchmarks show it's needed.
   4. Add save, save as, a dirty indicator, a "save before close" prompt, and preservation of the original encoding and line endings.
9. **Text copy and paste.** Use standard selection, clipboard, and cut/copy/paste. Also add "paste to replace side".
10. Add swap sides, refresh/rescan (F5), and a per-side read-only toggle. *(new)*
11. Add a toggle for word wrap, with alignment kept when wrapped lines span several visual rows. *(new; BC 5 added this)*
12. Add a toggle for showing whitespace characters and tabs, plus a tab width setting. *(new)*
13. **Toolbar view filters, matching BC:** All, Diffs, Same, Context, and Minor (Minor toggles whether unimportant differences count as differences; it needs Phase 7.3). *(new, from BC screenshot)*
14. Add a per-side **file info bar** showing modified time, size, the file format/rule in use (a dropdown, BC's "Everything Else"), the encoding, and the line endings. Each value can be changed from there. *(new, from BC screenshot)*
15. **Context menu on a line** *(new, from BC screenshot)*:
    - Align With… (Phase 4)
    - Isolate (Phase 4)
    - Replacement… (Phase 7.6)
    - Copy to Right/Left (the whole section)
    - Copy **Line** to Right/Left (only the current line)
    - Increase Indent / Decrease Indent
16. Detect external file changes with `fsnotify` and prompt the user to reload. Handle editors that save by writing a temp file and renaming it over the original. *(expanded)*

**Status: done (2026-11-29).** Every step validated in the running app (see the review table below), including the native-window checks.
- **New Go packages:**
  - `internal/editor`: `Doc`, one editable side. The frontend sends the whole text after edits.
    - Line endings: unchanged lines keep their own terminator, even in mixed files, and the final-newline state is kept.
    - Encoding/BOM and line-ending conversion.
    - Atomic save (temp file + rename, keeps the mode, follows symlinks).
  - `internal/watch`: fsnotify v1.9.0 (supports Go 1.17+), watching each file's *folder*, so rename-over saves are seen. Debounced.
- **`internal/ui`:** open comparisons live in a registry (`TextView.ID`) with `Rediff`, `SaveText` (incl. save-as), `SetFormat`, `ReloadText` (one side or both, optionally "reopen as" an encoding), `LineDiff`, `CloseText`. A `file-changed` event fires for external changes only (content compared, so our own saves are silent). Quitting with unsaved edits asks first (`OnBeforeClose`). macOS gets an Edit menu so ⌘C/⌘V/⌘X reach the web view.
- **Settings:** `wordWrap`, `showWhitespace`, `lineDetails`, `contextLines`. Only compare options trigger a re-diff (edits kept); look settings apply live.
- **Frontend:** `lib/textpanes.ts` drives both panes. Pure, tested modules: `align.ts` (row styling plus a separate geometry layer), `filter.ts`, `edits.ts`, `overview.ts`.
- **What each step became:**
  1. CodeMirror virtualizes; line numbers, row colours.
  2. Pixel scroll sync without wrap. With wrap, sync goes through the row at the top.
  3. Overview map (canvas) with the viewport box; click or drag to jump.
  4. First/prev/next/last (Shift+F7, F7, F8, Shift+F8) from the cursor row; "Difference 3 of 17".
  5. Line details pane with character-level highlights (`LineDiff`).
  6. and 13. All / Diffs / Same / Context (±N) collapse hidden sections into one-line bars on both sides. Minor counts ignored differences.
  7. Centre strip ▶/◀ per visible hunk, ⌘⌥→/⌘⌥←, Copy All. Each copy is one undo step.
  8. Editing with per-side undo/redo (CodeMirror history); 300 ms debounced re-diff, discarded if the text changed meanwhile; Save, Save As, dirty dot on the tab, save-before-close prompt.
  9. Native cut/copy/paste, context-menu versions via the Wails clipboard, "Paste to Replace Side".
  10. Swap, F5 reload (asks if dirty), per-side 🔒 read-only.
  11. Word wrap: visible rows are measured and the shorter side padded, so wrapped rows line up.
  12. Show whitespace; tab width from settings.
  14. Info bar: modified, size, lines, format (disabled until Phase 7), encoding ("Save as" converts, "Reopen as" re-reads), line endings.
  15. Context menu: Copy (Line/All) to Right/Left, indent, cut/copy/paste. Align With, Isolate and Replacement are shown but disabled (Phases 4 and 7).
  16. External change banner per side (Reload / Ignore), including deletion.
- **Tests:** Go: editor (round trips, mixed EOLs, conversion, failed-save safety, symlinks), watch (rename-over, debounce, stop), ui (edit/save/save-as/format/reload/events). Frontend: equal pane heights under every filter and with wrapped rows, copy edits against array splicing, filters, navigation, overview.
- **Verified in the running app by Claude:**
  - F8 / Shift+F8 navigation, "Difference n of N", line details with character highlights, the overview map.
  - Diffs and Context filters: collapsed bars, both panes level.
  - Copy via the centre strip, then ⌘Z restoring it (12 → 11 → 12 differences, the dirty state following).
  - Word wrap: an edited line that wraps to 6 rows is padded to match its 7-row partner, and the next row stays level.
  - Typing triggers a re-diff. Save writes the file (final newline kept, no temp file left). Our own save raises no banner; an outside edit does, and Reload picks it up.
  - Context menu (Phase 4/7 items disabled), Increase Indent plus undo.
  - Save-before-close prompt; Don't Save leaves the file untouched.
  - CRLF→LF conversion from the info bar removes the line-ending-only differences. No console errors.
- **Fixed during that check:**
  - CodeMirror's active-line fill hid the row colour of the cursor's row.
  - Undoing an edit inside a collapsed section scrolled the pane 3,600 px sideways. CodeMirror measured the cursor inside the collapsed block; a `scrollHandler` now scrolls to the bar vertically instead.
  - The details pane said "(no line)" before any row was selected.
- **Review pass (2026-11-29): each step checked against the code and in the app.**

  | Step | Validated by | Result |
  |---|---|---|
  | 1 Layout, virtualized | 100k-line pair opens in 1.35 s (dev build); only visible lines in the DOM | ✅ |
  | 2 Synced scrolling | Pixel sync; with wrap, the same lines sit at the same y after scrolling either pane past an unevenly wrapped line | ✅ |
  | 3 Overview map | Click at 75% scrolls to ~75%; minor (ignored) differences drawn grey | ✅ |
  | 4 Navigation | F7/F8, Shift+F8, ⤒/⤓, "Difference n of N" | ✅ |
  | 5 Line details | Character highlights; blank (not collapsed) with no current row | ✅ |
  | 6 View filter | Diffs, Same, Context 3 → 7 bars, Context 0 → 13 bars; panes stay level | ✅ |
  | 7 Copy left/right | Strip ▶/◀, ⌘⌥→, menu Copy / Copy Line / Copy All; each undone by one ⌘Z | ✅ |
  | 8.1–8.2 Buffer, undo | CodeMirror rope and per-side history | ✅ |
  | 8.3 Re-diff | 300 ms debounce. Go re-diff per edit: 2.5 ms at 10k lines, 21 ms at 100k (`BenchmarkRediff`). In the app at 100k lines: ~0.5 s round trip in the dev build, main thread blocked once for 54 ms, typing never stalls. **Full re-diff is enough; incremental not needed.** | ✅ |
  | 8.4 Save | Save, dirty dot and label, close prompt, encoding/line endings kept; Save re-creates a file deleted on disk | ✅ (Save As dialog: native check) |
  | 9 Copy/paste | Menu Cut/Copy/Paste via the Wails clipboard; Paste to Replace Side (CRLF normalized) and its undo | ✅ (⌘C/⌘V/⌘X: native check) |
  | 10 Swap, F5, read-only | Swap; Reload asks with unsaved edits; 🔒 blocks typing and disables copies into that side | ✅ |
  | 11 Word wrap | 6-row line padded to its 7-row partner; alignment kept while scrolling | ✅ |
  | 12 Whitespace, tab width | Tab arrow and space dots; tab width from Settings | ✅ |
  | 13 Toolbar filters, Minor | Minor on: ignored line counts (2 differences) and Same hides it; off: "1 difference (+1 ignored)" | ✅ |
  | 14 File info bar | Encoding "Save as" converts, "Reopen as" re-reads (asks first with edits), line endings convert | ✅ (format dropdown waits for Phase 7 rules) |
  | 15 Context menu | Copy to Right/Left, Copy Line, Copy All, indent | ✅ (Align With, Isolate: Phase 4; Replacement: Phase 7) |
  | 16 External changes | Rename-over edit and in-place edit → banner → Reload; deletion → banner, Save writes it back | ✅ |

- **Fixed in the review pass:**
  - **Histogram diff was quadratic** when many blocks tie as anchors: 139 ms for 100k lines with 1% changed (Myers: 11 ms), 432 ms at 200k. It now prefers the tied block nearest the middle, so the recursion splits evenly: 6.6 ms. Regression test `TestHistogramManyEqualBlocks`. Phase 1's benchmarks missed this because their changed lines were all the same text, so they never tied.
  - Copy All replaced the whole document, which threw the view back to the top. It is now one change per hunk, so the view stays put; still one undo step.
  - After a copy, focus moves to the side that changed, so ⌘Z undoes it right away (it used to stay on the menu or the other pane).
  - Save was disabled for a side whose file was deleted on disk; it is enabled now.
  - A page reload in `wails dev` left comparisons registered in Go, so their unsaved edits would block quitting. `Initial()` now forgets them.
  - `wails build` failed at "Generating bindings" when `frontend/dist` was empty: the app refused to start without a built frontend even in the bindings run. That run is now recognized by its `bindings` build tag.
  - The line details pane collapsed to zero height with no current row.
- **Verified by the user in the native window (2026-11-29):**
  - ⌘C / ⌘V / ⌘X in the panes (Edit menu): passed
  - quit prompt with unsaved edits: passed
  - Save As dialog: passed

## Phase 4: Align With and Isolate (Priority)

These are the features that make the tool smart, so budget extra time for them.

1. **Align With…** Right-click a line on one side, then right-click a line on the other and choose "Align with…". Store the pair as a user-defined anchor `(leftLine, rightLine)`.
2. Split the diff at each anchor. Diff the segments between anchors independently, then stitch the aligned rows back together. *(split from old 3.2)*
3. Allow multiple anchors, plus "Remove this alignment" and "Clear alignments" commands. *(split)*
4. Support aligning a multi-line selection against a multi-line selection, as BC 5's Text Merge does. *(new)*
5. **Isolate** *(rewritten to match BC)*. Right-click a line or selection on one side and choose "Isolate". The selected lines are removed from any changed-row pairing:
   1. The selected line becomes a one-sided row with a hatched filler opposite it.
   2. Its former partner on the other side also becomes one-sided, because a pair can't exist with one member.
   3. Lines that were *equal* are unaffected unless explicitly isolated. Decide whether isolating an equal line is allowed, or whether Isolate is only enabled on changed rows (check BC's behavior).
   4. Isolate takes effect immediately with no second click, unlike Align With, which needs a line picked on each side.
6. Add "Remove isolation" / "Remove alignment" on the marked line, plus a single "Clear all alignments and isolations" command. *(new)*
7. Show anchors and isolations visually. BC shows a gutter marker (the bracket next to the isolated line) and hatched filler rows. *(expanded)*
8. Persist both in the session. Store them by **line content plus a context hash**, not only by line number, so they survive external edits. *(expanded)*
9. When lines are edited, shift anchors and isolations with the buffer. If a constrained line is deleted, drop the constraint and notify the user. *(split from old 3.5)*
10. Test the edge cases:
    - overlapping anchors
    - anchors that cross each other (reject or warn)
    - anchors on filler rows
    - an anchor and an isolation on the same line (the newest wins, or reject)
    - isolating a line in a hunk of three or more lines, where the remaining lines must re-pair
    - edits that shift constrained lines
    - golden tests that reproduce the `Gibberish/1/2/3/4` vs `Gibberish/1/2/5/4` example exactly

**Status (2026-11-29): implemented, unit-tested, and checked in the running app by Claude (Chrome against `wails dev`). Waiting for the user's review.**
- **Decisions:**
  - **4.4 Block alignment:** the two selected blocks start on the same row, and lines inside a block are matched only with lines inside the other block (by the normal diff). A one-line-to-one-line alignment still forces the two lines onto one row, even if they differ.
  - **4.5.3 Isolating an equal line is allowed** (kept from Phase 1). It unpairs the line from its equal partner, which becomes one-sided too.
  - **Conflicts: newest wins, with a notice.** A new alignment replaces older ones that share a line with it or cross it, and trims isolations on its lines. A new isolation removes alignments on its lines; overlapping or adjacent isolations merge.
  - **4.8 Persistence before Phase 8:** constraints are remembered per file pair in `constraints.json` (settings folder, 200 most recent pairs), and also found for the swapped pair. This stands in for BC's auto-saved sessions until Phase 8 folds it into real sessions.
  - **Undo** after a constrained line was deleted brings the line back but not its constraint; the user is told when a constraint is dropped.
- **Engine (`internal/diff`):** `Anchor` gains `LeftEnd`/`RightEnd` for blocks. `Compare` diffs a block only against its partner. `AlignWith` breaks change runs at block edges, so a line outside a block never shares a row with one inside it (a test confirmed the block tests fail without this). `Validate` handles blocks (`ErrEmptyAnchor`, overlap, cross, isolated lines inside a block).
- **`internal/session`:** `LineRef` (text plus hashes of the 2 lines above and below), `Resolve`, which prefers matching context, then the nearest line, and refuses an ambiguous common line, plus the per-pair `Store`.
- **`internal/ui`:** `ConstraintSet` (1-based, inclusive ranges) travels with every `Rediff`; Go sanitizes it (newest wins) and returns what it applied. `CompareText` restores the pair's constraints; `ReloadText` re-finds them by content after the file changes on disk; notices report anything dropped.
- **Frontend:** `lib/constraints.ts` (model, newest wins, `mapRange` for edits), a marker gutter in each pane, menu items, a pending Align With shown in the status bar, and the constraint count with **Clear**.
- **CLI:** `-align L1-L2:R1-R2` aligns blocks too.
- **What each step became:**
  1. Align With: two right-clicks, one per side, with Esc to cancel. The first pick is marked with stripes, and the status bar says what to do next.
  2. Segments between anchors are diffed independently (Phase 1 engine), now including blocks.
  3. Any number of alignments; Remove Alignment; Clear All.
  4. Selections align as blocks, multi-line against multi-line (or one line).
  5. Isolate acts immediately on a line or a selection; the partner becomes one-sided, and the rest of the change re-pairs.
  6. Remove Isolation / Remove Alignment on a marked line; "Clear All Alignments and Isolations" in the menu and **Clear** in the status bar.
  7. Purple bar for aligned lines, orange bracket for isolated ones (like BC), stripes for a pending pick; hatched fillers as before.
  8. Stored by content plus context hash: restored on reopen and after swap, and re-found after reload. Lines inserted above elsewhere: still found. Line deleted elsewhere: dropped, with a notice.
  9. Constraints follow their lines through typing, inserted and deleted lines, and copies. One whose lines are all deleted is dropped, with a notice; a block shrinks or grows with its lines.
  10. **Edge cases tested:** overlapping and crossing anchors (newest wins: TS and Go); anchors on filler rows (menu disabled on gaps); an anchor and an isolation on one line (newest wins); isolating one line of a three-line change re-pairs the rest; edits that shift constrained lines; **golden test of the `Gibberish/1/2/3/4` vs `Gibberish/1/2/5/4` example** (`TestGibberishIsolateGolden`: isolate, then remove).
- **Tests:** Go: block anchors, including a 3,000-case randomized test that blocks keep to their region; validation; ui golden and re-pairing tests; sanitize; remembered, swapped and externally edited constraints; session resolve and store. Frontend: newest wins, `mapRange` for 10 kinds of edit, markers, JSON round trip.
- **Verified in the running app by Claude:**
  - Gibberish: Isolate on left "3" gives left-only 3, then right-only 5; bracket marker; "1 isolation · Clear".
  - Block Align With: left `foo` (2–4) with right `foo` (5–7) after the functions swapped places; `bar` becomes one-sided around it.
  - An inserted line above moves the alignment from 2–4 to 3–5; deleting the block drops it with a notice.
  - Right-click on a hatched gap disables Align With and Isolate.
  - Close and reopen restores the isolation; Swap moves it to the other side; an outside edit plus Reload re-finds it at the new line; Remove Isolation re-pairs 5|3.
  - Single-line Align With; a crossing one replaces it with a notice; Esc cancels a pending pick. No console errors.

## Phase 5: Folder Compare (Priority)

### 5a. Engine (headless) *(split)*

1. Walk both trees concurrently with `filepath.WalkDir` and a worker pool. Make the walk cancellable with a `context.Context`.
2. Classify each entry as identical, different, left-only, right-only, or newer/older.
3. Offer several compare methods, chosen per session *(expanded)*:
   1. Quick: size and mtime.
   2. Mtime **tolerance** (for example ±2 s for FAT/exFAT) and an option to ignore exact whole-hour offsets caused by DST or time zones. *(new)*
   3. Content: byte-by-byte on demand, or by hash.
   4. Rules-based: run the text engine with the session's ignore options, so files that differ only in whitespace show as "unimportant". *(new)*
4. Add include and exclude patterns (`*.go`, `node_modules`, `.git`) and optional `.gitignore` support. *(expanded)*
5. Handle symlinks with a choice of follow, compare the link target string, or skip. Detect cycles. *(expanded)*
6. Handle case-insensitive filesystems (macOS and Windows) when pairing names. *(new)*
7. Add **Align With** for folders: pair `foo_v1.txt` with `foo_v2.txt` manually. Persist the pair in the session. *(new)*
8. Add a flatten option to ignore folder structure and match by filename only. *(new)*

### 5b. UI

1. Show a tree view with expand/collapse, status columns (size, mtime, status), and per-folder roll-up status. *(expanded)*
2. Add filters: show all, differences only, orphans only, same only, newer left, and newer right.
3. Double-click a file to open the file compare view in a new tab. Route binary files to the binary view.
4. Add copy left, copy right, and copy to... for files and folders, with confirmation, overwrite prompts, and a progress/cancel dialog.
5. Add delete (to the system trash where possible), rename, "make folder", and touch (set mtime). *(expanded)*
6. Update the result incrementally after operations, instead of rescanning the whole tree. *(new)*

**Status (2026-11-29): implemented, unit-tested (Go and frontend), and checked in the running app by Claude (Chrome against `wails dev`). Waiting for the user's review.**
- **Verified in the running app by Claude:**
  - The tree, status marks, newer times, hatched missing sides, and counts all match a fixture with nested, one-sided, newer and empty folders. `.DS_Store` is excluded by default.
  - All six filters show exactly the expected rows.
  - Options dialog: Content plus `.gitignore` hides `build/` and leaves 3 files different.
  - Align With: `foo_v1.txt` paired with `foo_v2.txt` shows as same, with the purple bar, and the pair was restored after a reload.
  - Copy → on a file (Replace prompt; the time is kept) and on a left-only folder with a subfolder (both levels become same).
  - Rename on the right pairs the file with its left namesake.
  - Delete with Move to Trash goes through Finder's API with no error.
  - Double-click opens a text tab. No console errors.
- **Fixed during that check:**
  - The Modified column cut off the time; it's wider now.
  - The keyboard cursor kept its row position when rows changed, so it landed on another item; it now follows its item by key.
- **New package `internal/fsx`** (headless):
  - `Compare` scans both trees at once (a bounded pool of goroutines reads folders), pairs entries folder by folder, compares file pairs with a worker pool, and rolls the statuses up into each folder (`Counts`).
  - Everything can be cancelled through a `context.Context`, and progress goes through a callback.
  - `Rescan(keys)` and `Add(parent, side, name)` refresh only what an operation touched.
  - `PlanCopy`, `PlanCopyTo`, `PlanDelete` and `PlanSync` return `Action` lists; `Apply` runs them, keeps going after errors and returns an `Outcome` for each.
  - Trash: Finder's `trashItemAtURL` through cgo on macOS (so Put Back works), the freedesktop trash on Linux, `ErrNoTrash` elsewhere.
- **`internal/ui/folder.go`** binds it: `OpenFolder`, `ScanFolder`, `CancelFolder`, `CloseFolder`, `FolderPlan`, `FolderApply`, `FolderRename`, `FolderMakeDir`, `FolderTouch`, `FolderAlign`, `FolderUnalign`. A throttled `folder-progress` event reports progress. The view travels as flat pre-order rows, each with an `end` index, so the tree needs no nesting.
- **CLI:** `gocompare folders [flags] left right` prints what differs, or with `-sync mode`, what a sync would do. Exit codes follow `diff`.
- **Settings:** a `folder` section (default options) and a `sync` section (default sync choices). Older files get the defaults.
- **Decisions:**
  - **Statuses:** same, unimportant (Rules method only), different (with the newer side), left-only, right-only, and error. A folder takes the worst status below it. An empty folder on one side also makes its parent "different".
  - **Quick** compares size and time. **Content** compares bytes, and only when the sizes match. **Rules** checks bytes first, then the text engine with Settings' compare options. It skips binary files and files over 64 MB.
  - **Time tolerance** defaults to 2 s. "Ignore hour offsets" accepts whole-hour differences of 1 to 24 h, within the tolerance.
  - **Patterns** work like gitignore globs. Without a `/` they match a name at any depth; with one, they match from the top; `**` matches any number of folders. The default excludes are `.git` and `.DS_Store`.
    - Include patterns apply to files only. Folders they leave empty are hidden.
    - An entry that either side's `.gitignore` ignores is hidden on both sides.
  - **Symlinks** default to Follow. A link that leads back to a folder above it is shown as an error and not followed.
  - **Names** are paired exact match first, then ignoring case. "Auto" ignores case when either folder's file system does, which it detects by looking up a case-flipped path. A file and a folder with the same name stay as two separate entries.
  - **Align With (folders):** two items of the same kind in the same folder, or anywhere when the comparison is flattened. The pairs are remembered per folder pair in `folders.json`, including after a swap, and they follow a rename. This is a stand-in until Phase 8 sessions.
  - **Flatten:** files are paired by path when both sides have the same path, otherwise by name.
- **What each 5b step became:**
  1. A virtualized tree with both sides in one grid: name, size and modified per side, with a status mark in the middle. Folders show counts in their tooltip. The newer time is highlighted; a missing side is hatched; aligned items get a purple bar. Folders with differences start expanded.
  2. Filters: All, Diffs, Orphans, Same, Newer ◀ and Newer ▶. Folders stay visible while anything below them matches.
  3. Double-click (or Enter) opens a file pair in a text tab, which already handles binary files. A file on one side only shows a note instead.
  4. Copy → / ← Copy and Copy to Folder…, with a confirmation: Copy, or Replace / Skip Existing when files exist. Copying a folder skips files that are already the same, but a file you select is copied anyway. A progress overlay has Cancel.
  5. Delete asks Move to Trash or Delete Permanently, and offers a permanent delete when the trash can't be used. Also Rename, New Folder, and two kinds of touch: Set Time to Now, or Set Time from the other side.
  6. After each operation only the affected entries are rescanned. A flattened comparison, or a change at the root, redoes everything.
- **Keyboard:** arrows, Home/End, ←/→ to collapse or expand, Enter, ⌘⌫/Del, ⌘A, Shift/⌘-click to select, F5 to rescan, Esc to cancel a pending Align With.
- **Tests:** `fsx` has 20 tests, covering:
  - methods, roll-up, tolerance and hour offsets
  - include, exclude and `.gitignore` (including negation, and an entry ignored on one side only)
  - patterns
  - symlinks in all three modes, with a cycle
  - case pairing, Align With, flatten, cancel, progress
  - copy, apply and rescan; deleting, renaming, making folders and touching
  - every sync mode
  - a mirror applied, then compared again as identical
  - an empty-folder removal that keeps excluded files
  - copy to a folder, and the XDG trash

  The ui layer adds tests for the view, operations, rejecting paths outside the folders, Align With persisting after a swap, sync plans, touch and cancel. The frontend adds tests for filters, visibility, ranges, paths and summaries.

## Phase 6: Folder Sync *(new; this is a separate session type in BC)*

1. Add sync modes: update left → right, update right → left, update both, and mirror (with deletes).
2. Show a **preview/dry-run** of the planned actions before applying them. Require this for mirror mode.
3. Add options: delete to trash vs. permanent delete, copy empty folders, and preserve timestamps and permissions.
4. Write an action log and summarize the results. Keep going on errors and report them at the end.

**Status (2026-11-29): implemented, unit-tested, and checked in the running app by Claude. Waiting for the user's review.**
- **Verified in the running app by Claude:**
  - Update-right preview: 4 copies, one of them a replace, and 3 skips with their reasons ("neither is newer", "right is newer").
  - Changing the mode marks the preview stale and disables Apply.
  - Mirror to right with permanent deletes:
    - The preview lists 7 copies and 2 deletes, and the confirmation is red.
    - Apply copied 7 files and deleted 2.
    - The log lists the deletes first, all ok.
    - `gocompare folders` then reports only the aligned foo pair, which the CLI doesn't know about.
- **Fixed during that check:** a stale preview's heading named the newly chosen mode, not the mode the plan was made with.
1. **Modes:** update right, update left, update both, mirror to right, and mirror to left.
   - Updates copy new and newer files. They never delete, and never overwrite a newer file; such files are listed as skipped with the reason.
   - A file that differs where neither side is newer (for example, same time but different content) is skipped as a conflict.
   - Mirrors copy every difference and delete what exists only on the target side.
   - Same and unimportant files are left alone.
2. **Preview:** the Sync tab (a new tab type, `sync`, opened from Home's "Sync Folders…", the folder view's "Sync…", or Recent) always previews first. It lists each action with its reason, plus a "skipped" list.
   - **Apply** works only on a preview that matches the current choices. Changing anything marks the preview stale.
   - A plan with deletes needs a red "Delete and Sync" confirmation.
   - Before overwriting, Apply checks whether a file appeared since the preview; if one did, it doesn't overwrite it.
3. **Options:** move deletes to the trash (default) or delete permanently; copy empty folders; keep modification times (default); keep permissions. "Save as Defaults" stores them in Settings.
   - Copies go through a temporary file and a rename, so a target is never half-written.
   - Mirror deletes files one by one. It then removes a folder only if the folder is empty, so a folder holding excluded or hidden files is kept, with a note.
   - In each run, deletes come first, then new folders, then copies. That way a file can replace a folder of the same name.
4. **Log and results:** every run, including copies and deletes from the folder view, is logged to `logs/<time>-<title>.log` in the settings folder. The newest 50 logs are kept.
   - The results panel shows the totals, each error or note, and the log's path.
   - Errors don't stop the run.

## Phase 7: Smart Compare and Rules

1. Detect moved blocks (lines that appear in both files but in a different order) and mark them differently.
2. Add fuzzy line matching, using similarity scoring to pair changed lines inside a hunk instead of treating them as delete+add. This replaces the simple pairing from Phase 1.8.
3. Add **important vs. unimportant differences.** Classify text as comments, strings, or whitespace using per-language grammar. Show unimportant differences in a muted color and let navigation skip them. *(new; core BC concept)*
4. Add **file-type rules**: map glob → rule set (grammar, ignore options, tab width, encoding). Ship a small built-in set (Go, JS/TS, Python, JSON, XML, CSV). *(new)*
5. Add an "ignore patterns" regex setting, such as timestamps and IDs.
6. Add **replacements**: treat `regexA` on the left as equal to `regexB` on the right (for example, renamed identifiers). *(new)*
7. Handle binary files with a byte compare and a hex side-by-side view. *(detection moved to Phase 1.3)*
8. Add optional external converters: run a command (for example `pdftotext`) to turn a file into text before comparing. *(new)*

**Status (2026-11-29): implemented, unit-tested, and checked in the running app by Claude (Chrome against `wails dev`). Waiting for the user's review.**
- **Verified in the running app by Claude:**
  - Go rules picked by name: comment-only changes are grey.
  - The moved `Tax` function shows amber on both sides, and the status bar reads "1 moved block".
  - Similarity pairing: the edited `Total` lines sit opposite each other, and the inserted `log.Println` stands alone.
  - Replacement… prefilled `oldHelper` → `newHelper`, and applying it turned the row unimportant ("+1 ignored · 1 replacement").
  - Format dropdown: Everything Else makes comments real changes (and the moved block grows to include its comment); "by name" goes back.
  - Hex view: 7 differing bytes, sizes, highlighted bytes, and Next/Prev through 3 differences.
  - Settings: the file types editor; an ignore pattern made two logs "identical, apart from ignored differences".
  - A converter made two `.up` files identical, with "via upper", the locks on and Save disabled.
  - No console errors. The user's settings were put back afterwards.
- **Fixed during that check:**
  - The replacement prefill spanned from the first to the last difference on a line. With equal token counts it now takes the first differing word.
  - The hex view's last row was misaligned, because whitespace-only padding was dropped.
  - The info bar showed a format dropdown and empty encoding menus for binary files; it now says "Binary".
- **Indent heuristic (added 2026-11-30, after the check):**
  - **The problem:** after the replacement, histogram matched Discount's `}` to the moved function's brace, so Discount's brace showed as deleted.
  - **The fix:** `diff/slider.go` ports git's `--indent-heuristic`, with the same scoring and constants as xdiff's `xdl_change_compact`. A run of pure deletions or insertions slides while the lines at its edges match, and the position with the best indent and blank-line score wins.
    - Runs may include minor (skipped) lines, which matters when comments are unimportant: the `// Tax…` comment line sat inside the deleted run.
    - Anchored and isolated lines never move.
  - **Where it's on:** always in the app (`diff.Options.IndentHeuristic`). The CLI uses it only with `-indent-heuristic`, so `gocompare diff` still matches `diff -u`.
  - **Tests:**
    - A function inserted between two others ends up as the whole function plus its blank line, from every possible starting offset, for insertions and deletions.
    - A fixed line blocks a slide.
    - 3,000 random scripts stay valid and just as short.
    - A third of the constrained random cases run with it on: anchors stay on one row and isolated lines stay unpaired (also checked over 40 extra seeds, about 240,000 cases).
    - A regression test with the exact files from the app check fails without the heuristic and passes with it.
  - **Bug found by those random tests:** a run inside an Align With block could slide out of the block, because a run's own line becomes an equal line when it slides. That line must be free to move as well.
  - **Speed:** re-diff is unchanged (2.6 ms at 10k lines, 23 ms at 100k).
  - **Not yet seen in the running app:** `wails dev` exited after the Go rebuild.
- **One mechanism for 7.3, 7.5 and 7.6:** comments (when they're unimportant), ignore patterns and replacements are all applied to the *comparison key*, never to the shown text. That way, lines that differ only in those parts become the existing "same but unimportant" rows. Minor, navigation and the overview map handle them with no new code. A line that held *only* such text (a comment line, a timestamp line) may come and go, like a blank line under IgnoreBlankLines.
- **What each step became:**
  1. **Moved blocks** (`diff.DetectMoves`): runs of deleted lines that reappear, unchanged by key, elsewhere among the inserted lines. Longer blocks are claimed first, and each line belongs to at most one move.
     - A block needs at least 2 non-trivial lines, or one line of at least 16 characters, so shuffled `}` and blank lines don't count.
     - Moved lines are never paired with other lines. They're shown amber with a bar (also in the overview map), and "Go to Moved Lines" in the context menu jumps to the other place. The status bar counts moved blocks.
     - A setting turns it off. The CLI has `-json -moves`.
     - 200k lines with 2,000 changes: 1 ms.
  2. **Similarity pairing** (`pairSimilar`) replaces in-order pairing.
     - An order-keeping dynamic program pairs lines whose character-pair similarity (case-insensitive) is at least 0.45.
     - Lines left over *between* good pairs are paired in order, so a rewrite still sits opposite what replaced it.
     - Runs bigger than 250×250 lines, and 1:1 runs, are paired in order.
     - The Phase 0 spike case now pairs `100 … lazy dog` with `100 … sleepy dog`. The `iota`/`theta` fixture doesn't change: no pair there reaches the threshold.
     - `AlignOptions.InOrder` keeps the old behavior.
  3. **Important vs. unimportant (`rules/grammar.go`):** a small line-based lexer per grammar.
     - Grammars: C-like, Go, Python, `#` (shell, YAML…), SQL, CSS, XML/HTML and JSON.
     - It handles strings with escapes, raw and multi-line strings (Go backticks, Python triple quotes) and multi-line block comments.
     - A removed comment leaves no trailing or double space, so `x := 1 // a` equals `x := 1`.
     - Only comments can be unimportant; strings stay important (decision).
  4. **File types:** `rules.FileType` holds a name, file-name globs, a grammar, "comments unimportant", and optional tab width, fallback encoding and compare options.
     - 10 built-in types: Go, JS/TS, C-family, Python, Shell/YAML/TOML, SQL, CSS, XML/HTML, JSON and CSV. The first match wins; otherwise the rules are "Everything Else".
     - Settings has a File types editor (add, remove, reorder, reset to built-ins).
     - The info bar's format dropdown is now live. It picks a type for this comparison, and the choice is remembered for the file pair.
     - The folder compare's "text rules" method uses each file's type too. The CLI has `-type auto|Name`.
  5. **Ignore patterns:** regular expressions in Settings (one per line), checked when Settings are saved. The CLI has `-ignore-regex`.
  6. **Replacements:** the context menu's Replacement… opens a dialog, prefilled from the current difference widened to whole words. A selection on the clicked side is used instead when there is one.
     - Matches can be plain text (default) or regular expressions.
     - Replacements apply to this file pair only. They're remembered with its alignments, and swapped back when the pair is opened the other way round.
     - The CLI has `-replace OLD=NEW`.
  7. **Hex view** for binary files: `BinaryCompare` sends up to 16 MB of each file, and the frontend shows virtualized 16-byte rows with the offset, hex and characters.
     - Differing bytes are highlighted, F7/F8 move between differences, and the bar shows "N bytes differ" plus the sizes.
     - Bytes are compared **at the same offsets**: an inserted byte shifts everything after it (decision; realignment can come later).
  8. **Converters** (`internal/convert`): each has a name, file-name globs and a command, with `{file}` standing for the file's path.
     - Commands run directly, never through a shell, so a file name can't inject anything. They time out after 30 s and their output is capped at 64 MB.
     - A converted side is read-only and the info bar shows "via <name>". Save is refused, so the original (a PDF, say) is never overwritten; Save As writes the text and turns the side into a plain file.
     - The original's bytes are kept separately, for change detection and the size shown.
- **Not done (deliberate):**
  - Per-file-type ignore patterns: they're global only.
  - Converters in folder compares.
  - Grammar-based "strings are unimportant".
  - Realigning bytes in the hex view.
- **Tests:**
  - Go: moves (including 2,000 random cases checking that no line is claimed twice and rows stay in order), similarity pairing, comment stripping in every grammar, unimportant comments, ignore patterns, replacements (plain, regex, per side, invalid), type matching, converters (quoting, `{file}`, failures, Save refused, Save As), the binary compare, settings validation, and remembered and swapped rules.
  - CLI: exit codes for `-type`, `-ignore-regex`, `-replace` and `-moves`.
  - Frontend: the replacement guess, move partners, and hex formatting and lookup.
- **Speed:** re-diff is unchanged (2.3 ms at 10k lines, 23 ms at 100k), and aligning 1M lines still takes about 30 ms.

## Phase 8: Sessions (Priority)

1. Define the `Session` JSON schema: type (file, folder, or sync), left path, right path, options, rules, filters, alignment anchors, isolations, folder alignments, and the name and timestamp. *(expanded)*
2. Build a session manager with save, save as, rename, delete, a recent list, and optional folders/groups for saved sessions. *(expanded)*
3. **Auto-save** unnamed sessions to "recent", so reopening a pair restores its options and anchors. *(new; BC does this)*
4. Add `gocompare --session name` on the command line. (`gocompare left right` moved to Phase 2.)
5. Version the schema and write migration functions so older sessions still load. Add a golden test for each schema version.

> **Note:** Sessions are listed after Folder Compare, but the schema is shared by every phase. Consider starting a minimal session (paths + options) in Phase 2 and extending it each phase.

**Status (2026-11-30): implemented, tested, and checked in the running app by Claude (Chrome against `wails dev`). Waiting for the user's review.**
- **Verified in the running app by Claude:**
  - **Migration of the user's real data:** the old `constraints.json` (left.go/right.go, with a replacement) and `folders.json` (L/R, one Align With pair) became two auto-saved sessions, with stable ids and their state intact. Both showed up again in the app ("1 replacement", "1 aligned").
  - **Save Session** from a text tab (with a group): the tab title became the session name.
    - Reopening from Home restored the Diffs filter and the replacement.
    - Rename moved the session to another group, and the open tab's title followed.
  - **Sync session:** Mirror to right saved as "Backup test". Opening the same folders swapped showed **Mirror to left**.
  - **Deleting it** from Home (with confirmation): the open tab fell back to "Sync: L ↔ R".
  - **Folder tab:** the filter (Orphans) was restored after closing and reopening.
  - `gocompare sessions` listed the saved session from the real config. No console errors.
  - The test sessions were deleted from the user's config afterwards.
- **Fixed during that check:**
  - **The page froze in an infinite loop.** Binding a tab to its session always replaced the tab object, so the folder and sync tabs' "paths changed" effects reopened the session, which bound it again. Now `bindTab` returns the same tabs when nothing changes (test added), and those tabs reopen only when their paths really change.
  - **The sync tab's Save Session button stayed disabled,** because `FolderSession.id` wasn't reactive.
  - **The folder filter was saved as "All" on every open,** a side effect of that fix: the effect saving the filter ran before the saved filter was restored. Saving now starts disabled until the filter is restored.
- **Note:** `wails dev` prints `Unknown message from front end: runtime:ready` when a browser page connects. It's harmless; bound calls work.
- **Model:** every open comparison is bound to a session record in `sessions.json` (settings folder).
  - **Auto-saved (unnamed):** one per kind and pair of paths, found the other way round too. It's restored whenever that pair is opened, and its state is written as it changes. This replaces Phases 4–7's `constraints.json` and `folders.json`.
  - **Named:** made with "Save Session…". From then on the tab writes to the named session, and its pair's auto-saved session stays as it was.
- **What each step became:**
  1. **Schema** (`internal/session`): `Session{id, name, group, kind, left, right, created, modified}` plus one state block per kind.
     - `text`: alignments, isolations, replacements, file type, view filter, Minor.
     - `folder`: compare options (including Align With pairs) and the tree filter.
     - `sync`: mode, sync and apply options, and compare options.
     - Lines are still stored by content plus context, so alignments survive edits.
  2. **Session manager:**
     - Save Session… / Save As… in the status bar of the text, folder and sync tabs, with a name and an optional group (existing groups are suggested). Names are unique, ignoring case.
     - Home lists the sessions by group: open, ✎ rename or move to a group, × delete (with confirmation). Recent stays as it was.
     - A tab bound to a named session shows the session's name as its title and "Session: name" in the status bar.
  3. **Auto-save:** reopening a pair restores the text view filter and Minor, the folder options and filter, and the sync choices, in addition to the earlier alignments and rules.
     - Opened the other way round, the state is swapped too: alignments, replacements, folder Align With pairs, and the sync *direction* (mirror-right becomes mirror-left).
     - Unnamed sessions are capped at 200 (least recently used dropped). Named sessions are never dropped.
  4. **Command line:**
     - `gocompare --session NAME` (also `-session` and `--session=NAME`) opens the app with that session (by name, ignoring case, or by id). An unknown name opens Home with a warning.
     - `gocompare sessions` lists the saved sessions.
  5. **Versions and migration:** `sessions.json` has `version: 1`.
     - A file from a newer gocompare is refused, not overwritten. A file that can't be read is never overwritten either, because named sessions would be lost.
     - Version 0 (the old per-pair files) migrates on first use with stable ids. The old files are left in place.
     - Golden tests cover both: `testdata/v0` (old files → migrated sessions) and `testdata/v1` (reads and writes back byte for byte).
     - Future versions add an entry to `upgrades`, plus a golden file.
- **Decisions:**
  - A named session is opened by its id, so it follows its paths: changing a side's path, or swapping, updates the session.
  - Opening a pair that's already open in a session's tab focuses that tab (one tab per pair).
  - Deleting a session that a tab is using: the tab carries on with the pair's auto-saved session.
  - Global settings (compare options, algorithm) stay global. A session overrides what's per comparison: the file type, replacements, the folder options.
- **Tests:**
  - `session`: migration and v1 golden files, newer and corrupt files, auto-saved sessions (swapped, kinds kept apart, other state kept), named sessions (save as, unique names, rename, delete, a deleted session not recreated), and the cap with concurrency.
  - `ui`: auto-save of the text view; named text sessions (binding, auto-saved session untouched, reopening, rename, delete then fallback, the "no longer exists" notice); folder and sync sessions (options, filter, swapped direction); `--session` at startup.
  - CLI: the three `--session` spellings and their errors, and `gocompare sessions`.
  - Frontend: tab dedupe, titles and binding.

## Phase 9: Optional Extras (Edit This List)

- Syntax highlighting (chroma on the Go side, or CodeMirror language modes on the frontend).
- Find and replace, go to line, and bookmarks.
- Archive (zip/tar) compare, treating archives as folders.
- **Table compare** for CSV/TSV with key columns, so rows are matched by key instead of position. *(new)*
- Themes (dark and light), configurable fonts, and keyboard shortcut mapping (with a BC-compatible preset).

**Status (2026-11-30): all five implemented and tested, and checked in the running app by Claude (Chrome against `wails dev`). Syntax colors still need one look after a dev-server restart (see below). Waiting for the user's review.**
- **Verified in the running app by Claude:**
  - **Table compare:** two CSVs open as a table. Columns are matched by name, and an extra `origin` column is shown (italic where it's missing).
    - Choosing `id` as the key pairs reordered rows correctly: a changed qty, a case change, kiwi right-only, fig left-only.
    - Ignore case removes the case difference.
  - **Archive compare:** `tree` against `tree.zip` shows the "archive" badge and the right statuses, and Copy → is disabled with the read-only reason. Double-click opens the file from the extracted copy.
  - **Keys:** F8, ⌘F (find panel with replace, 6 matches), ⌘F2 (bookmark, still there after closing and reopening the tab), ⌘, (Settings).
  - **Beyond Compare preset:** no clashes, ⌘N goes to the next difference, and tooltips follow (⌘R). The user's preset was put back afterwards.
- **Bug found and fixed:** **syntax highlighting showed nothing.**
  - CodeMirror logged "plugin crashed: tags is not iterable". npm had installed **three copies of `@lezer/common`** (nested under commands, language and highlight, because `package.json`'s `overrides` pins it), and node props are numbered per copy, so the highlighter read the wrong prop.
  - Fix: `@lezer/common` 1.5.5 is now a direct dependency (one shared copy, after `npm dedupe`).
  - A new test (`test/syntax.test.ts`) runs real highlighting end to end; it reproduced the crash before the fix.
  - The running dev server still served its old pre-bundled copies, so the Vite cache (`node_modules/.vite`) was cleared; the next `make gui-dev` re-bundles.
- **New packages** (pinned exactly, each released more than two weeks earlier): `@codemirror/search` 6.7.2 and `@codemirror/legacy-modes` 6.5.5. `@codemirror/language` 6.13.1 and `@lezer/highlight` 1.2.5 were already installed and are now direct dependencies. npm needs `--cache $TMPDIR/npmcache` in the sandbox.
- **Syntax highlighting:** CodeMirror's stream-parser modes, about 30 languages picked by file name (`lib/languages.ts`, tested).
  - Colors come from CSS classes (`tok-*`) with light and dark values. They're muted so diff colors stay readable, and unimportant rows stay grey.
  - Settings › Appearance › Syntax highlighting turns it off.
- **Find and replace, go to line, bookmarks:**
  - Find/replace is CodeMirror's search panel, styled to the theme; replace is offered only when the side is editable. Go to line is CodeMirror's too.
  - Bookmarks are a gutter marker per side that moves with edits. Toggle, next and previous work across both sides in row order.
  - Bookmarks are saved in the session by content plus context (like alignments), so they survive outside edits and reloads, and swap sides with the pair.
  - The context menu gained Add/Remove Bookmark, Find…, Replace… and Go to Line….
- **Keyboard shortcuts** (`lib/keymap.ts`, tested):
  - One dispatcher listens in the capture phase, so app shortcuts win over the editor's own keys. It routes commands to the active tab (text, folder, table, and the hex view's Prev/Next).
  - 22 commands; the folder and table views also navigate differences.
  - Two presets: **gocompare** (the earlier keys) and **Beyond Compare style** (⌘/Ctrl+N/P for differences, +R/+L to copy, +H to replace, +G for go to line, F3 for find next). *The BC bindings are from memory of BC's defaults; check them against BC's documentation.*
  - Settings › Keyboard: pick a preset, then add a shortcut (click Add, press the keys) or remove one for any command. Overrides survive a preset switch, and clashes are reported.
  - Keys are read by physical key, so ⌥ on macOS doesn't change a letter. Menus and tooltips show the shortcuts in effect.
- **Fonts and themes:** system/light/dark and the code font existed. Added an interface font and size (Settings › Appearance).
- **Table compare** (`internal/table`, new tab kind `table`):
  - Opens automatically when both files are .csv/.tsv/.tab. Text and table views each have an "Open as" button for the other.
  - The delimiter is detected (tab for .tsv; otherwise the most consistent of , ; | tab) or chosen. Header row is optional; with headers, columns are matched by name and extra columns are shown.
  - **Key columns** pair rows by their values, even when reordered; without keys, rows pair by a line diff of whole rows.
  - Cells compare exactly, or ignoring case and/or trimming spaces. Repeated keys pair in order, with a notice. Tables are capped at 500,000 rows.
  - Side-by-side grid (virtualized), differing cells highlighted, key columns marked, and All/Diffs/Same/Orphans filters.
  - Options and the filter are saved in the session (auto-saved and named).
- **Archive compare:** zip (and jar/war/apk/docx/xlsx…), tar, tar.gz/tgz and tar.bz2 open as folders, against a folder or another archive. The archive is extracted to a temporary folder on the first scan, with progress and Cancel.
  - Extraction keeps modification times (so size-and-time compare works) and skips entries that would land outside the folder ("zip slip"), links and special files. It's limited to 200,000 files and 8 GB.
  - An archive side is **read-only**: copying into it, deleting, renaming, new folders, setting times, and syncs that would write to it are refused in Go, and disabled in menus and the toolbar. Copying out of an archive works.
  - The temporary folder is removed when the tab closes. `gocompare folders` takes archives too.
- **Tests:**
  - table: key pairing (reordered, added and removed rows, extra columns), all keys matching when reordered, no keys, case and space options, duplicates, delimiter detection, ragged rows.
  - fsx archives: zip and tar.gz extraction with times kept, zip-slip and absolute paths refused, links skipped, compared with a folder, limits, cancel.
  - ui: table compare (classify, keys, remembered options and filter, named session, errors); archive folder compare (classify, read-only refusals, copying out, temporary folder removed); bookmarks persisting through an outside edit and a swap.
  - Frontend: keymap (normalizing, physical keys, presets, overrides, clashes, display), languages, the table grid, and tab binding.
- **Not done (deliberate):** keyboard-shortcut changes inside the folder tree's own keys (arrows, Enter, Delete stay fixed); editing a file opened from inside an archive (it's a temporary copy); xz archives (not in Go's standard library).

## Phase 10: Polish and Release

1. Run large-file performance passes: profile, memory-map where useful, and cap intra-line diff on huge lines. (Virtualization moved to Phase 3.1.)
2. Write integration tests and UI smoke tests (Wails + Playwright, or similar).
3. Set up accessibility basics: keyboard-only operation and colors that don't rely on red/green alone (offer a color-blind palette). *(new)*
4. Build for Windows, macOS, and Linux with GoReleaser. Add macOS code signing/notarization and a Windows installer. *(expanded)*
5. Write documentation with a shortcut cheat sheet.

**Status (2026-11-30): implemented. The Go and Vitest suites pass. The Playwright smoke tests ran on the user's machine: 7 of 9 passed on the first run, and both failures were test mistakes (now fixed; rerun pending). Checked in the running app (`make gui-dev`). The release workflow runs on the first tag.**
1. **Performance pass:** new worst-case benchmarks (`BenchmarkRediffHard`, `BenchmarkTableKeyed`, `BenchmarkCompareTree`), profiled with pprof.

   | Benchmark | Before | After |
   |---|---|---|
   | Re-diff, 100k lines of code (Go rules, moves, big rewritten runs) | 135 ms | **45 ms** |
   | Folder compare, 20k files by content | 728 ms, **10.3 GB** allocated | **312 ms, 58 MB** |
   | Table compare, 200k rows keyed (with JSON) | 188 ms | (unchanged) |
   | Re-diff, 100k lines, 1% changed | 25 ms | (unchanged) |

   - **Fixes:** similarity scoring now uses sorted packed bigrams with a merge (hash maps were 32% of the time). Comment stripping skips lines without any delimiter characters (22% before). Byte comparison reuses pooled buffers, instead of allocating two 256 KB buffers per file pair.
   - **Not done (decision): memory-mapping.** Every file is decoded into strings, so mapping would save one copy at best, and would complicate files that change while open. The intra-line cap (10 KB / 2,000 tokens per line pair) was already in place.
2. **Smoke tests** (`frontend/e2e`, `make e2e`, CI job `e2e`): Playwright 1.65.1 drives the built frontend in the installed Chrome, so there's no browser download.
   - The Go side is replaced by a stand-in that replays **answers recorded from the real backend**. `TestE2EFixtures` runs the real `ui.App` on sample files and writes `frontend/e2e/fixtures.json`, with paths as `/e2e/…` and times in UTC. Like the golden files, the test fails when the backend's answers change; refresh with `-update`.
   - Covered: text compare (equal pane heights, F8, change-kind gutter, syntax tokens, Shift+F10 menu, ⌘F); folder compare (tree, Orphans filter, keyboard menu); table compare (keyed rows); keyboard-only (Tab, ⌘/ cheat sheet, ⌘, Settings); the colour-blind palette.
   - **Runs outside the sandbox only.** With local binding allowed, the preview server starts, but Chrome can't launch inside the macOS sandbox. Run `make e2e` yourself. The e2e files are type-checked apart from Node's `process`.
   - **First run, 7 of 9 passed.** Both failures were test mistakes. The Orphans check looked for "a.txt", which matches "extra.txt"; it now matches whole row names. F8 from below the only difference had nowhere to go, because F8 doesn't wrap; the test now starts at the top of the file.
3. **Accessibility:**
   - A **colour-blind palette** (Settings › Appearance): Okabe-Ito orange for changed, blue for removed, reddish purple for added, in both themes.
   - A **change-kind gutter** in the text panes: `~` changed, `−` removed, `+` added, `↕` moved, `≈` unimportant. The folder view already had status symbols.
   - **Context menus from the keyboard** (Shift+F10, the Menu key) in the text panes and the folder tree.
   - Status bars are `role="status"` (announced by screen readers).
   - Commands work from the keyboard; ⌘/ lists them.
   - **In-app check (`make gui-dev`, Chrome):** syntax colours (the Phase 9 fix), the change-kind gutter, F8 ("Difference 1 of 2"), Shift+F10 in a text pane and in the folder tree, the ⌘/ cheat sheet and the colour-blind palette all work. It found two palette bugs, both fixed:
     - The overview strip is drawn on a canvas that redrew on theme changes but not palette changes. It now redraws on both.
     - Moved blocks (dark yellow) were hard to tell from "changed" (orange). In this palette they're now bluish green (Okabe-Ito); green is safe here because no red remains.
4. **Release:**
   - `.goreleaser.yaml` builds the command-line tool, CGO off, for linux/darwin/windows × amd64/arm64 (checked here with `make dist-cli`), into a draft release with checksums.
   - `.github/workflows/release.yml` (on `v*` tags) builds the **desktop app** on each OS's runner with Wails v2.12.0 and attaches it: a macOS universal `.app` (signed with `codesign`, notarized with `notarytool` and stapled when the `MACOS_*`/`APPLE_*` secrets are set), a Windows NSIS installer, and a Linux tar.gz (Ubuntu 22.04, WebKitGTK 4.0).
   - `make release-check` runs `goreleaser check` and a snapshot build. GoReleaser isn't installed here (and needs a newer Go than 1.24), so the config is checked as YAML only.
5. **Docs:**
   - `docs/USER_GUIDE.md` covers every feature, settings, data locations and the command line.
   - `docs/SHORTCUTS.md` is **generated from the keymap**; `test/docs.test.ts` fails if it drifts (`UPDATE_DOCS=1` regenerates it).
   - In the app: ⌘/ or the **?** button shows the cheat sheet with the shortcuts in effect.

## Phase 11: Options Maybe later

- Export a diff report (HTML, unified diff, patch), for both text and folder compares.
- Git integration: `git difftool` / `git mergetool` setup instructions and a `--wait` flag so git blocks until the tab closes.
- **3-way Text Merge** (left / base / right → output) with conflict navigation and resolution. This is a large feature and a BC Pro feature. *(new)*
- **Image compare** with side-by-side, overlay, and pixel-difference views. *(new)*
- **Clipboard compare**: diff the clipboard against a pane or against a previous clipboard. *(new)*
- **Shell integration**: Finder/Explorer "Select left side" / "Compare to left" menu items. *(new)*
- **Scripting/automation**: a batch mode that runs compares and writes reports, for CI. *(new)*
- Remote sources: SFTP, FTP, S3, and similar. *(new, low priority)*

## Suggested Milestones

| Milestone | Contents | Result |
|---|---|---|
| M0 ✅ | Phase 0 | CLI diff working; Wails rendering spike validated (done 2026-11-29) |
| M1 ✅ | Phases 1–3 | Usable file diff and editor in a tabbed app (done 2026-11-29) |
| M2 | Phase 4 | Align With and Isolate working |
| M3 | Phases 5–6 + minimal Phase 8 | Folder compare, sync, and sessions (5–6 done 2026-11-29; Phase 8 done 2026-11-30) |
| M4 | Phase 7 + rest of Phase 8 | Rules, unimportant differences, and full sessions (done 2026-11-30, pending the in-app check of Phase 8) |
| M5 | Phases 9–10 | Extras and release (implemented and checked in the app 2026-11-30; first release pending a tag) |

## Risks

1. **Constraint model (anchors and isolations).** It affects the diff engine, the view model, and the session format. Settle it in Phase 1.2, even though you build the UI for it in Phase 4. Otherwise you'll have to rework the engine later.
2. **Editor component vs. your own engine.** *(new)* If the frontend editor insists on computing its own diff or can't render filler rows cleanly, synced scrolling and alignment both break. That's why the Phase 0.5 spike exists.
3. **Go ↔ frontend data volume.** *(new)* Sending a million aligned rows over the Wails bridge is slow. Send viewport-sized windows of rows plus a compact diff map for the overview.
4. **Unimportant-difference classification.** *(new)* Per-language grammar can grow without end. Start with a regex-based tokenizer per language, not full parsers.
5. **Destructive folder operations.** *(new)* Sync and delete can lose data. Default to the trash and require a preview for mirror mode.
