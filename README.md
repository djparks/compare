# gocompare

A file and folder comparison tool in Go, inspired by Beyond Compare. It
compares text side by side with aligned rows and synced scrolling, lets you
copy and edit between sides, and supports **Align With** and **Isolate** to
fix up how lines are matched. It also compares folder trees, copies and
deletes between them, and syncs them (with a preview of every change).
Comparisons are saved as sessions: automatically per pair, or by name.

The project has reached **Phase 10** (polish and release): a desktop app
(Wails + Svelte + CodeMirror) for text, folder, table and archive
comparisons with folder sync and sessions, plus the `gocompare diff`,
`gocompare folders` and `gocompare sessions` command lines.

- **[User guide](docs/USER_GUIDE.md)** and **[keyboard shortcuts](docs/SHORTCUTS.md)**
- [Plan.md](Plan.md): the roadmap and each phase's status

## Releases

Push a tag like `v1.0.0`: GoReleaser publishes the command-line tool for
Linux, macOS and Windows, and the release workflow adds the desktop app
(macOS `.app`, signed and notarized when the signing secrets are set (see
[macOS signing](docs/macOS-Signing.md)); a Windows installer; Linux). `make dist-cli` builds the command-line binaries
locally; `make release-check` dry-runs GoReleaser.

## Requirements

- **Go 1.24** (the project is pinned to `go 1.24.13`; don't upgrade it yet)
- **Node.js 22+ and npm** (for the desktop app's frontend)
- **Wails CLI v2.12.0** (for the desktop app). This is the newest Wails
  release that supports Go 1.24.

## Build and run the command-line tool

```sh
make build                 # builds bin/gocompare
# or: go build -o bin/gocompare ./cmd/gocompare
```

Compare two files:

```sh
bin/gocompare diff left.txt right.txt          # unified diff, 3 lines of context
bin/gocompare diff -U 0 left.txt right.txt     # no context lines
bin/gocompare diff -json left.txt right.txt    # aligned rows as JSON
bin/gocompare diff -align 13:14 left.txt right.txt        # Align With: left line 13 opposite right line 14
bin/gocompare diff -isolate left:4 -json left.txt right.txt   # Isolate: never pair left line 4 (or left:4-6)
bin/gocompare diff -i -b -B left.txt right.txt  # ignore case, whitespace changes, blank lines
bin/gocompare diff -diff-algorithm histogram left.txt right.txt  # often more readable, and faster on big files
bin/gocompare diff -json -intraline char left.txt right.txt      # rows with character-level highlights
bin/gocompare diff -indent-heuristic left.txt right.txt   # place ambiguous blocks like git (not diff -u compatible)
bin/gocompare diff -type auto a.go b.go          # file-type rules: comment-only changes don't count
bin/gocompare diff -ignore-regex '\d{4}-\d\d-\d\d' -replace oldName=newName a.txt b.txt
bin/gocompare help
bin/gocompare diff -h                           # all flags
```

Compare options (the short names follow GNU `diff`):

| Flag | Ignores |
|---|---|
| `-i` | case differences |
| `-b` | changes in the amount of whitespace |
| `-w` | all whitespace |
| `-B` | added or removed blank lines |
| `-Z` | whitespace at line end |
| `-ignore-leading-space` | whitespace at line start |
| `-ignore-eol` | LF vs CRLF vs CR, and a missing final newline |

Files are decoded automatically: UTF-8, or UTF-16 with or without a BOM.
Anything else is read as Windows-1252, or another encoding set with
`-encoding ISO-8859-1`. A Windows-1252 file and a UTF-8 file with the same
text compare as identical.

Exit status matches `diff`: **0** if the files are identical, **1** if they
differ, **2** on error.

Folders compare on the command line too (same exit codes):

```sh
bin/gocompare folders left/ right/                     # what differs (size and time)
bin/gocompare folders -method content left/ right/     # compare file contents
bin/gocompare folders -exclude 'node_modules,*.tmp' -gitignore left/ right/
bin/gocompare folders -sync mirror-right left/ right/  # print what a sync would do; changes nothing
bin/gocompare folders -h                               # all flags
```

Saved sessions (named in the app with "Save Session…"):

```sh
bin/gocompare sessions                 # list them
bin/gocompare --session "Nightly"      # open the app with one
```

Try it on the test fixtures:

```sh
bin/gocompare diff cmd/gocompare/testdata/left.txt cmd/gocompare/testdata/right.txt
```

## Run the desktop app

One-time setup: install the Wails CLI. `GOTOOLCHAIN=local` makes Go fail
instead of silently downloading a newer toolchain.

```sh
GOTOOLCHAIN=local go install github.com/wailsapp/wails/v2/cmd/wails@v2.12.0
wails doctor
```

Then, from the repo root:

```sh
make gui-dev     # run with hot reload (also served at http://localhost:34115)
make gui         # build cmd/gocompare/build/bin/gocompare.app
```

Open the built app on two files or folders, or with no arguments for the
home screen:

```sh
cmd/gocompare/build/bin/gocompare.app/Contents/MacOS/gocompare left.txt right.txt
```

In the app:

| Action | How |
|---|---|
| Compare | Home: type or browse two paths (or drop them), then **Compare**. Drop two items anywhere to compare them. |
| Replace one side | Drop a file onto that pane, or edit its path and press Enter |
| Next / previous difference | F8 / F7, or Alt+↓ / Alt+↑ |
| First / last difference | Shift+F7 / Shift+F8 (or ⤒ / ⤓) |
| Edit | Type in either pane; ⌘Z / ⇧⌘Z undo and redo per side. The comparison updates as you type. |
| Copy a difference to the other side | ▶ / ◀ in the centre strip, ⌘⌥→ / ⌘⌥← for the one under the cursor, or right-click (also Copy Line, Copy All) |
| Save | ⌘S saves both edited sides; ⇧⌘S is Save As for the focused side. Encoding and line endings are kept unless you change them in the info bar. |
| Show All / Diffs / Same / Context, Minor | Toolbar filters (Minor counts ignored differences as differences) |
| Wrap, show whitespace, line details | Toolbar toggles (saved in settings) |
| Read-only side | 🔒 next to the path |
| Align With | Right-click a line (or select lines) → **Align With…**, then right-click the partner line(s) on the other side → **Align With …**. Esc cancels. A purple bar marks aligned lines. |
| Isolate | Right-click a line (or selection) → **Isolate**: it is never paired with anything. An orange bracket marks it. |
| Remove or clear | Right-click a marked line → **Remove Alignment / Remove Isolation**, or **Clear** in the status bar. Alignments and isolations are remembered for the pair of files and follow their lines through edits. |
| Reload both files | F5 or ⌘R (asks first if there are unsaved edits) |
| Close tab / next tab | ⌘W / Ctrl+Tab |
| Settings (theme, font, ignore options, algorithm) | ⚙ or ⌘, |

Settings and the recent list are saved in `~/Library/Application Support/gocompare`
on macOS (`os.UserConfigDir()` elsewhere).

## Development

| Command | What it does |
|---|---|
| `make test` | Run all tests |
| `make race` | Run all tests with the race detector |
| `make check` | gofmt check, `go vet`, race tests and lint (what CI runs) |
| `make lint` | golangci-lint if installed, otherwise staticcheck |
| `make fuzz` | Fuzz the diff engine for 30 s |
| `make bench` | Diff engine benchmarks |
| `make bench-large` | Whole pipeline on a 1M-line, 12 MB file |
| `make frontend` | Install and build the frontend into `frontend/dist` |
| `make frontend-check` | Frontend type check (`svelte-check`) and unit tests (Vitest) |
| `make golden` | Rewrite golden test files after an intended output change |

## Project layout

```
cmd/gocompare      command-line entry point
internal/diff      line diff (Myers, histogram), Align With / Isolate, aligned rows,
                   intra-line highlights, hunks
internal/textio    file loading and saving: encodings, line endings, binary detection
internal/rules     compare options -> comparison keys (ignore case, whitespace, ...)
internal/report    unified diff output
internal/settings  settings and recent comparisons (JSON in the user config dir)
internal/ui        Go methods the desktop frontend calls; comparison view model
frontend           Svelte + TypeScript frontend (embedded into the binary)
Plan.md            roadmap and Beyond Compare feature comparison
```
