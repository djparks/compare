# gocompare

A file and folder comparison tool in Go, inspired by Beyond Compare. It
compares text side by side with aligned rows and synced scrolling, lets you
copy and edit between sides, and supports **Align With** and **Isolate** to
fix up how lines are matched. Folder compare, folder sync and saved sessions
are planned.

The project is at **Phase 0**: a command-line diff (`gocompare diff`) plus a
throwaway Wails + CodeMirror spike that tests the GUI approach. See
[Plan.md](Plan.md) for the full roadmap.

## Requirements

- **Go 1.24** (the project is pinned to `go 1.24.13`; don't upgrade it yet)
- **Node.js and npm** (only for the GUI spike)
- **Wails CLI v2.12.0** (only for the GUI spike). This is the newest Wails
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
differ, **2** on error. Folder compare isn't implemented yet.

Try it on the test fixtures:

```sh
bin/gocompare diff cmd/gocompare/testdata/left.txt cmd/gocompare/testdata/right.txt
```

## Run the GUI spike (Wails + CodeMirror)

The spike lives in `spike/wailsview`. It's a separate Go module, so Wails
isn't a dependency of the main project.

1. Install the Wails CLI. `GOTOOLCHAIN=local` makes Go fail instead of
   silently downloading a newer toolchain:

   ```sh
   GOTOOLCHAIN=local go install github.com/wailsapp/wails/v2/cmd/wails@v2.12.0
   wails doctor
   ```

2. Run `GOTOOLCHAIN=local go mod tidy` in `spike/wailsview` to fetch the Go
   dependencies:

   ```sh
   cd spike/wailsview
   GOTOOLCHAIN=local go mod tidy
   ```

3. Start it in dev mode (hot reload), or build an app:

   ```sh
   wails dev                 # or from the repo root: make spike
   wails build               # or from the repo root: make spike-build
   ```

   On macOS, open the built app with two files to compare:

   ```sh
   ./build/bin/gocompare-spike.app/Contents/MacOS/gocompare-spike \
       ../../cmd/gocompare/testdata/left.txt ../../cmd/gocompare/testdata/right.txt
   ```

With no file arguments, the spike shows a generated sample. See
[spike/wailsview/README.md](spike/wailsview/README.md) for the manual
verification checklist and frontend-only tests (`npm test`).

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
| `make golden` | Rewrite golden test files after an intended output change |

## Project layout

```
cmd/gocompare      command-line entry point
internal/diff      line diff (Myers, histogram), Align With / Isolate, aligned rows,
                   intra-line highlights, hunks
internal/textio    file loading and saving: encodings, line endings, binary detection
internal/rules     compare options -> comparison keys (ignore case, whitespace, ...)
internal/report    unified diff output
spike/wailsview    Phase 0 GUI spike (separate Go module)
Plan.md            roadmap and Beyond Compare feature comparison
```
