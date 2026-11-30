# gocompare user guide

gocompare compares files, folders, tables and archives side by side, and
helps you merge the differences. It's modelled on Beyond Compare. Keyboard
shortcuts are in [SHORTCUTS.md](SHORTCUTS.md); press ⌘/ (Ctrl+/) in the
app for the same list.

## Starting a comparison

- **Home** (the first tab): pick a left and a right path (type them, use
  **File…**/**Folder…**, or drop them on the window), then **Compare**. Two
  files open a text comparison, two CSV/TSV files a table, and two folders
  (or archives) a folder comparison. **Sync Folders…** opens a sync instead.
- **Drag and drop**: two items anywhere compare them; one item on a side of
  an open comparison replaces that side.
- **Command line**: `gocompare left right` opens the app on two paths;
  `gocompare --session NAME` opens a saved session.
- **Recent** on Home lists what you compared lately; **Sessions** lists the
  ones you saved by name.

## Text comparisons

The two files are shown side by side with matching lines level, filler
(hatched) opposite added or removed lines, and changed words highlighted.
Next to the line numbers a symbol marks each change: `~` changed, `−`
removed, `+` added, `↕` moved, `≈` unimportant.

- **Navigate**: F7/F8 (previous/next difference), Shift+F7/F8 (first/last),
  or click the overview map on the right. The line details pane (toolbar
  **Details**) shows the current line pair one above the other with
  character-level highlights.
- **Filters**: All, Diffs, Same and Context (differences with a few lines
  around them) collapse the rest. **Minor** counts unimportant differences
  as differences.
- **Edit**: both sides are editable (🔒 locks one). **Copy →** / **← Copy**
  copy the current difference; the context menu also copies a single line
  or the whole file. Each copy is one undo step. Save with ⌘S (both sides)
  or the side's **Save**/**Save As…**. Encoding and line endings can be
  changed in the info bar under each path.
- **Find and replace**: ⌘F, ⌘⌥F (replace), F3/⇧F3; **Go to line**: ⌘L.
- **Bookmarks**: ⌘F2 toggles one on the cursor's line, F2/⇧F2 move between
  them. They're kept with the session.
- **Align With**: right-click a line (or a selection) on one side, choose
  **Align With…**, then right-click a line on the other side. Those lines
  are put on one row and everything else is compared around them.
- **Isolate**: right-click a line and choose **Isolate** to stop it from
  being paired with anything; its old partner becomes one-sided too.
- **Moved blocks** are shown in amber; **Go to Moved Lines** in the context
  menu jumps to the other place.
- **External changes**: if a file changes on disk, a banner offers to
  reload it.

### Rules: what counts as a difference

- **Settings › Ignore when comparing**: case, whitespace (leading, trailing,
  amount, all), blank lines and line endings. Ignored differences are shown
  muted ("unimportant").
- **File types** (Settings › File types; the format menu in the info bar
  picks one for a comparison): rules by file name, such as Go or Python.
  With **Differences in comments are unimportant**, a change only inside a
  comment is muted. A type can also set its own tab width, encoding and
  compare options.
- **Ignore patterns** (Settings › Smart compare): regular expressions, one
  per line, removed before comparing (timestamps, IDs).
- **Replacements** (context menu › Replacement…): text on the left that
  counts as equal to other text on the right, such as a renamed identifier.
  They belong to the pair of files.
- **Converters** (Settings › Converters): a command that turns a file into
  text before comparing, such as `pdftotext -layout {file} -` for PDFs. A
  converted side is read-only.

Binary files open in a hex view (byte for byte, at the same offsets).

## Folder comparisons

Both trees are shown together with sizes, times and a status symbol per
row (`=` same, `≠` different, `◀`/`▶` newer on the left/right, `◧`/`◨` only
on the left/right). Folders with differences start expanded.

- **Compare** method: size and time (fast), content (byte by byte), or
  content with the text rules. **Options…** has time tolerance, ignoring
  whole-hour offsets, include/exclude patterns, `.gitignore`, symbolic links,
  case-insensitive names and flatten.
- **Filters**: All, Diffs, Orphans, Same, Newer ◀, Newer ▶.
- **Operations** (toolbar and context menu): copy to the other side or to
  another folder, delete (to the trash, or permanently), rename, new
  folder, and set modification times. Each asks first and can be cancelled.
- **Align With** pairs two items with different names (say `foo_v1.txt`
  and `foo_v2.txt`).
- **Archives** (zip, jar, tar, tar.gz, tar.bz2…) open as folders, against a
  folder or another archive. An archive side is read-only.

## Folder sync

**Sync…** (or **Sync Folders…** on Home) chooses a direction (update or
mirror, to the right, to the left, or both ways) and options (trash,
times, permissions, empty folders). **Preview** lists every copy and delete
with the reason, and **Apply** carries out exactly that preview. Updates
never overwrite a newer file; mirrors also delete what exists only on the
target. Every run is logged in the settings folder's `logs`.

## Table comparisons

CSV and TSV files open as tables. Choose **Keys** (the columns that
identify a row) to pair rows by value even when they're in a different
order; without keys, rows are paired in order with a diff. Columns are
matched by header name. Differing cells are highlighted; **Ignore case**
and **Trim spaces** relax the comparison. **Open as Text** shows the plain
files.

## Sessions

Every comparison is saved automatically per pair of paths: alignments,
isolations, replacements, the chosen file type, bookmarks, view filters,
folder options and sync choices come back when you compare the same paths
again (even the other way round). **Save Session…** in the status bar keeps
a named copy; Home lists named sessions by group, where you can rename,
regroup and delete them.

## Settings

⌘, (Ctrl+,): theme (system, light, dark), code and interface fonts, syntax
highlighting, a colour-blind palette (blue and orange instead of red and
green), compare defaults, file types, keyboard shortcuts (with a Beyond
Compare-style preset), and more.

Settings, sessions and logs are kept in the operating system's settings
folder, in `gocompare`: `~/Library/Application Support/gocompare` on macOS,
`%AppData%\gocompare` on Windows, `~/.config/gocompare` on Linux.

## Command line

```sh
gocompare diff [flags] left right      # unified diff; -json for aligned rows
gocompare folders [flags] left right   # folder (or archive) differences; -sync MODE previews a sync
gocompare sessions                     # saved sessions
gocompare --session NAME               # open the app with one
gocompare help
```

`gocompare diff -h` and `gocompare folders -h` list every flag. Exit status
follows `diff`: 0 identical, 1 different, 2 error.
