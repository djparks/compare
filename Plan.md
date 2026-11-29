# Plan: A Beyond Compare-Style Diff Tool in Go

I wrote this plan from my own knowledge of Beyond Compare's features and the Go ecosystem. I didn't search for sources. Check library versions and APIs before you commit to them.

## Recommended Stack

- **GUI:** Fyne is pure Go and cross-platform, but its custom text editing and scrolling are limited. Gio gives you more rendering control, with more work. Wails (Go backend with a web frontend, such as Monaco or CodeMirror) is the fastest route to a good text editor and synced scrolling. For a "simpler" tool, I recommend **Wails**. Fyne is the pure-Go alternative.
- **Diff:** Implement Myers diff yourself or use `sergi/go-diff`. Add a line-level pass, then a word or character pass inside changed lines.
- **Persistence:** JSON session files under `os.UserConfigDir()`.
- **File watching:** `fsnotify`.
- **Testing:** Go's `testing` package with golden files.

## Suggested Layout

```
/cmd/gocompare        main entry
/internal/diff        line/word diff, alignment, moves
/internal/fsx         folder walking, compare, copy
/internal/session     save/load sessions
/internal/editor      buffer, undo/redo, save
/internal/ui          views, or Wails frontend
/testdata
```

## Phase 1: Core Engine (Priority)

1. Define the data model: `Line`, `Hunk`, `DiffResult`, and `AlignedRow {Left *Line, Right *Line, Kind}`. Kinds are same, changed, left-only, and right-only.
2. Implement line diff with Myers, normalizing line endings and encodings (UTF-8, UTF-16, BOM).
3. Implement intra-line diff (word or character) for changed rows.
4. Build the aligned-row generator. It pads the shorter side with blank filler rows so left and right stay in step. This is the basis for matched scrolling.
5. Add compare options: ignore whitespace, ignore case, ignore blank lines, and ignore line endings.
6. Add unit tests with fixtures and benchmarks on large files.
7. Tab or multi-session UI.
8. Drag and drop of files and folders.

## Phase 2: File Compare View (Priority)

1. Build a side-by-side layout with line numbers, a gutter, and color-coded rows.
2. **Synced scrolling.** Both panes scroll from the same aligned-row index, so matching lines stay level. Add a center or overview map that shows diff locations.
3. Add next and previous difference navigation (F7/F8 or similar) with a status bar showing "diff 3 of 17".
4. **Copy left or right.** Provide per-hunk arrows in the gutter, plus "copy selected hunk" and "copy all" commands.
5. **Manual editing.** Make both panes editable. Re-diff incrementally after each edit with a debounce. Add undo/redo, save, save as, and a dirty indicator.
6. **Text copy and paste.** Use standard selection, clipboard, and cut/copy/paste. Also add "paste to replace side".
7. Detect external file changes and prompt the user to reload.

## Phase 3: Align With and Isolate (Priority)

These are the features that make the tool smart, so budget extra time for them.

1. **Align With…** Right-click a line on one side, then right-click a line on the other and choose "Align with…". Store the pair as a user-defined anchor `(leftLine, rightLine)`.
2. Split the diff at each anchor. Diff the segments between anchors independently, then stitch the aligned rows back together. Allow multiple anchors, plus a "Clear alignments" command.
3. **Isolate.** Right-click a selection and choose "Isolate". Pull the selected lines out of the main diff as a separate region. Compare that region against its counterpart, or against the other side's chosen selection, and treat the rest of the file as independent segments.
4. Show anchors and isolated regions visually with markers and a distinct color. Persist both in the session.
5. Test the edge cases: overlapping anchors, anchors that cross each other (reject or warn), and edits that shift anchored lines.

## Phase 4: Folder Compare (Priority)

1. Walk both trees concurrently with `filepath.WalkDir` and a worker pool.
2. Classify each entry as identical, different, left-only, right-only, or newer/older.
3. Compare by size and mtime first (quick). Offer a full content comparison using a hash or byte comparison on demand.
4. Show a tree view with an expand/collapse icon, status columns, and filters (show only differences, only orphans, and so on).
5. Add copy left, copy right, and copy to... for files and folders, with confirmation, overwrite prompts, and a progress/cancel dialog.
6. Double-click a file to open the file compare view.
7. Add include and exclude patterns (`*.go`, `node_modules`, `.git`) and symlink handling.
8. Add delete, rename, and "make folder" operations.

## Phase 5: Sessions (Priority)

1. Define the `Session` JSON schema: type (file or folder), left path, right path, options, filters, alignment anchors, isolated regions, and the name and timestamp.
2. Build a session manager with save, save as, rename, delete, and a recent list.
3. Add a home screen listing saved sessions. Add a command-line `gocompare --session name` and `gocompare left right`.
4. Version the schema so older sessions still load.

## Phase 6: Smart Compare

1. Detect moved blocks (lines that appear in both files but in a different order) and mark them differently.
2. Add fuzzy line matching, using similarity scoring to pair changed lines inside a hunk instead of treating them as delete+add.
3. Apply a language-aware option that ignores comments or whitespace.
4. Handle binary files by detecting them and comparing bytes, with a hex view as a later step.
5. Add a "ignore patterns" regex setting, such as timestamps and IDs.

## Phase 7: Optional Extras (Edit This List)

- Syntax highlighting (chroma).
- Find and replace, go to line, and bookmarks.
- Export a diff report (HTML, unified diff, patch).
- Git integration (`git difftool` setup).
- Archive (zip/tar) compare.
- Themes (dark and light), configurable fonts, and keyboard shortcut mapping.

## Phase 8: Polish and Release

1. Handle large files by virtualizing the row rendering and memory-mapping where useful.
2. Write integration tests and UI smoke tests.
3. Build for Windows, macOS, and Linux with GoReleaser.
4. Write documentation with a shortcut cheat sheet.

## Suggested Milestones

| Milestone | Contents | Result |
|---|---|---|
| M1 | Phases 1–2 | Usable file diff and editor |
| M2 | Phase 3 | Align With and Isolate working |
| M3 | Phases 4–5 | Folder compare and sessions |
| M4 | Phases 6–8 | Smart compare and release |

**Main risk:** The design of anchors and isolation affects the diff engine, the view model, and the session format. Settle that data model in Phase 1, even though you build the UI for it in Phase 3. Otherwise you'll have to rework the engine later.

Edit the list freely. When you're ready, tell me which phase to start on and I can draft the Go types and the Myers diff package.