<script lang="ts">
  import { onDestroy, onMount, untrack } from "svelte";
  import { showEnd } from "../lib/actions";
  import { lineHeightFor } from "../lib/align";
  import { api, clipboard, onFileChanged } from "../lib/api";
  import { dropZone } from "../lib/drop";
  import { other, type Side } from "../lib/edits";
  import { firstHunkFrom, hunkAt, nextHunk, prevHunk, type FilterMode } from "../lib/filter";
  import { docTop } from "../lib/geometry";
  import type { MenuEntry } from "../lib/menu";
  import { app, errorText } from "../lib/state.svelte";
  import { tabTitle, type CompareTab } from "../lib/tabs";
  import { describeRange, type Range } from "../lib/constraints";
  import { TextPanes, type MenuTarget, type ViewConfig } from "../lib/textpanes";
  import { FLAG_MOVED, type DiffData, type FileChange, type FileInfo, type Replacement, type SideName, type TextView } from "../lib/types";
  import ContextMenu from "./ContextMenu.svelte";
  import FileInfoBar from "./FileInfoBar.svelte";
  import HexView from "./HexView.svelte";
  import ReplacementsDialog from "./ReplacementsDialog.svelte";
  import SessionDialog from "./SessionDialog.svelte";
  import { guessReplacement, movedPartner } from "../lib/rulesui";
  import { languageFor, type LangKey } from "../lib/languages";
  import LineDetails from "./LineDetails.svelte";
  import OverviewMap from "./OverviewMap.svelte";

  let { tab, active }: { tab: CompareTab; active: boolean } = $props();

  const NAMES: Record<Side, SideName> = { 1: "left", 2: "right" };
  const isMac = navigator.platform.toLowerCase().includes("mac");
  const MOD = isMac ? "⌘" : "Ctrl+";
  const ALT = isMac ? "⌥" : "Alt+";

  // --- comparison state -------------------------------------------------
  let id = $state(0); // Go-side comparison id (0: none, or binary)
  let info = $state<[FileInfo | null, FileInfo | null]>([null, null]);
  let dirty = $state<[boolean, boolean]>([false, false]);
  let binary = $state(false);
  let identical = $state(false);
  let algorithm = $state("");
  let diffMillis = $state(0);
  let error = $state("");
  let loading = $state(false);
  let loadedPaths = ["", ""]; // what the view shows, so a save-as doesn't reload

  let leftPath = $state("");
  let rightPath = $state("");
  let leftEl = $state<HTMLDivElement>();
  let rightEl = $state<HTMLDivElement>();
  let panes: TextPanes | null = null;

  // --- view state ---------------------------------------------------------
  let mode = $state<FilterMode>("all");
  let minor = $state(false);
  let readOnly = $state<[boolean, boolean]>([false, false]);
  let cursorRow = $state(-1);
  let focusSide = $state<Side>(1);
  /** Bumped whenever rows or the filter change, so derived UI recomputes. */
  let rev = $state(0);
  /** Bumped when alignments, isolations or a pending Align With change. */
  let consRev = $state(0);
  let banners = $state<Partial<Record<SideName, FileChange>>>({});
  let menu = $state<{ x: number; y: number; items: MenuEntry[]; side: Side } | null>(null);
  let strip = $state<{ i: number; y: number; h: number }[]>([]);
  let viewport = $state<[number, number]>([0, 0]);

  let settings = $derived(app.settings);
  let lineH = $derived(lineHeightFor(settings?.fontSize ?? 13));
  let wrap = $derived(settings?.wordWrap ?? false);
  let whitespace = $derived(settings?.showWhitespace ?? false);
  let showDetails = $derived(settings?.lineDetails ?? true);
  let contextLines = $derived(settings?.contextLines ?? 3);
  // --- rules (Phase 7) ------------------------------------------------------
  let fileType = $state("");
  let fileTypeChosen = $state(false);
  let typeTabWidth = $state(0);
  let replacements = $state<Replacement[]>([]);
  let moves = $state<[number, number, number][]>([]);
  let repDialog = $state<{ prefill: { left: string; right: string } | null } | null>(null);
  let typeNames = $derived((settings?.fileTypes ?? []).map((t) => t.name));
  let tabWidth = $derived(typeTabWidth || (settings?.tabWidth ?? 4));
  // Syntax highlighting mode per side, by file name.
  let languages = $derived<[LangKey | null, LangKey | null]>(
    settings?.syntax === false ? [null, null] : [languageFor(info[0]?.path ?? tab.left), languageFor(info[1]?.path ?? tab.right)],
  );
  /** A command's first shortcut, for menus and tooltips. */
  const key = (cmd: string) => app.keymap.label(cmd);
  // Text made by a converter can't be saved over the original: read-only.
  $effect(() => {
    for (const i of [0, 1] as const) if (info[i]?.converter && !readOnly[i]) readOnly[i] = true;
  });

  // Hunks that count under the Minor toggle, for navigation and status.
  let counted = $derived.by(() => {
    void rev;
    return panes ? panes.counted : [];
  });
  let allHunks = $derived.by(() => {
    void rev;
    return panes ? panes.hunks : [];
  });
  let rowsView = $derived.by(() => {
    void rev;
    return panes ? panes.rows : [];
  });
  let currentHunk = $derived(hunkAt(counted, cursorRow));
  let anyDirty = $derived(dirty[0] || dirty[1]);

  $effect(() => app.setDirty(tab.id, anyDirty));

  // --- loading --------------------------------------------------------------

  // Load when the tab's paths change (but not after a save-as, which only
  // renames the side).
  $effect(() => {
    const { left, right } = tab;
    leftPath = left;
    rightPath = right;
    if (left === loadedPaths[0] && right === loadedPaths[1]) return;
    void load(left, right);
  });

  // Compare settings changed: re-diff the current text (edits are kept).
  let seenSettingsRev = app.settingsRev;
  $effect(() => {
    const r = app.settingsRev;
    if (r === seenSettingsRev) return;
    seenSettingsRev = r;
    if (id) void queueRediff(true);
    else if (binary) void load(tab.left, tab.right);
  });

  // View settings apply live.
  $effect(() => {
    const cfg = viewConfig();
    panes?.configure(cfg);
  });

  $effect(() => {
    const f = { mode, context: contextLines, minor };
    if (!panes) return;
    untrack(() => {
      panes!.setFilter(f);
      rev++;
      // Keep the cursor's row in view as sections collapse or expand.
      const row = cursorRow;
      if (row >= 0) requestAnimationFrame(() => panes?.scrollToRow(row));
    });
  });

  function viewConfig(): ViewConfig {
    return { lineHeight: lineH, wrap, whitespace, tabWidth, readOnly: [readOnly[0], readOnly[1]], languages };
  }

  async function load(left: string, right: string) {
    loading = true;
    loadedPaths = [left, right];
    try {
      const v = await api.compareText(left, right, tab.session ?? "");
      if (loadedPaths[0] !== left || loadedPaths[1] !== right) {
        if (v.id) void api.closeText(v.id); // superseded by a newer load
        return;
      }
      if (id) void api.closeText(id);
      id = v.id;
      error = "";
      banners = {};
      showView(v);
    } catch (e) {
      if (id) void api.closeText(id);
      id = 0;
      info = [null, null];
      dirty = [false, false];
      binary = false;
      error = errorText(e);
    } finally {
      loading = false;
    }
  }

  function showView(v: TextView) {
    info = [v.left, v.right];
    // The session's saved view, and the tab's name.
    restoring = true;
    mode = (["all", "diffs", "same", "context"].includes(v.filter) ? v.filter : "all") as FilterMode;
    minor = v.minor;
    queueMicrotask(() => (restoring = false));
    app.bind(tab.id, v.session ? { id: v.session.id, name: v.session.name } : null);
    binary = v.left.binary || v.right.binary;
    cursorRow = -1;
    if (!binary) {
      panes?.load(v.leftLines, v.rightLines, v);
      for (const s of [1, 2] as const) panes?.pane(s).setBookmarks(v.bookmarks.filter((b) => b.side === NAMES[s]).map((b) => b.line));
    }
    applyMeta(v);
  }

  function applyMeta(d: DiffData) {
    if (d.notice) app.toast(d.notice, "info");
    identical = d.identical;
    algorithm = d.algorithm;
    diffMillis = d.diffMillis;
    dirty = [d.leftDirty, d.rightDirty];
    fileType = d.fileType;
    fileTypeChosen = d.fileTypeChosen;
    typeTabWidth = d.tabWidth;
    replacements = d.replacements;
    moves = d.moves;
    rev++;
  }

  function applyDiff(d: DiffData) {
    // The backend may have dropped constraints that no longer fit.
    if (panes && JSON.stringify(d.constraints) !== JSON.stringify(panes.constraintsJSON())) {
      panes.cons.load(d.constraints);
      consRev++;
    }
    panes?.setDiff(d);
    applyMeta(d);
    // Bookmarks moved with the edits; keep the session's copy in step.
    if (bookmarkCount() > 0) saveBookmarks();
    if (panes) cursorRow = panes.cursorRow(focusSide);
  }

  // --- re-diff after edits (debounced) ------------------------------------

  let timer: ReturnType<typeof setTimeout> | undefined;
  let edited = new Set<Side>();
  let queue: Promise<void> = Promise.resolve();

  function onEdited(side: Side) {
    edited.add(side);
    dirty[side - 1] = true; // confirmed (or not) by the re-diff
    clearTimeout(timer);
    timer = setTimeout(() => void queueRediff(), 300);
  }

  function queueRediff(force = false): Promise<void> {
    clearTimeout(timer);
    queue = queue.then(() => rediff(force));
    return queue;
  }

  async function rediff(force: boolean) {
    if (!panes || !id || (!force && edited.size === 0 && !panes.stale())) return;
    const sides = edited;
    edited = new Set();
    const versions = panes.versions();
    const l = sides.has(1) ? panes.pane(1).text() : null;
    const r = sides.has(2) ? panes.pane(2).text() : null;
    try {
      const d = await api.rediff(id, l, r, panes.constraintsJSON());
      const now = panes.versions();
      // Edited again meanwhile: a newer re-diff is already scheduled.
      if (now[0] === versions[0] && now[1] === versions[1]) applyDiff(d);
    } catch (e) {
      sides.forEach((s) => edited.add(s));
      app.toast(errorText(e));
    }
  }

  /** Waits until the rows match the documents. */
  async function flush() {
    for (let i = 0; i < 5 && panes && (edited.size > 0 || panes.stale()); i++) await queueRediff();
  }

  // --- bookmarks, find, commands --------------------------------------------

  function bookmarkCount(): number {
    return panes ? panes.pane(1).bookmarks().length + panes.pane(2).bookmarks().length : 0;
  }

  function saveBookmarks() {
    if (!panes || !id) return;
    const list = ([1, 2] as const).flatMap((s) => panes!.pane(s).bookmarks().map((line) => ({ side: NAMES[s], line })));
    void api.setBookmarks(id, list).catch(() => {});
  }

  function toggleBookmark(side: Side = focusSide) {
    if (!panes || !id) return;
    const p = panes.pane(side);
    p.toggleBookmark(p.cursorLine());
    saveBookmarks();
  }

  /** Jumps to the next (dir 1) or previous (-1) bookmark, across both sides in row order. */
  function goToBookmark(dir: 1 | -1) {
    if (!panes) return;
    const marks = ([1, 2] as const)
      .flatMap((s) => panes!.pane(s).bookmarks().map((line) => ({ s, row: panes!.rowOfLine(s, line) })))
      .sort((a, b) => a.row - b.row);
    if (marks.length === 0) {
      app.toast(`No bookmarks yet: ${key("bookmark.toggle") || "the context menu"} adds one.`, "info");
      return;
    }
    const at = cursorRow;
    const next = dir > 0 ? (marks.find((m) => m.row > at) ?? marks[0]!) : ([...marks].reverse().find((m) => m.row < at) ?? marks[marks.length - 1]!);
    panes.scrollToRow(next.row);
    panes.pane(next.s).view.focus();
  }

  let hex = $state<{ step(d: number): void }>();

  /** Runs a keyboard command (see lib/keymap.ts); false when it doesn't apply here. */
  function runCommand(cmd: string): boolean {
    if (menu) return false;
    if (binary) {
      if (cmd === "diff.next" || cmd === "diff.prev") hex?.step(cmd === "diff.next" ? 1 : -1);
      else if (cmd === "reload") void reload("both");
      else return false;
      return true;
    }
    const p = panes?.pane(focusSide);
    switch (cmd) {
      case "diff.next":
        goTo("next");
        break;
      case "diff.prev":
        goTo("prev");
        break;
      case "diff.first":
        goTo("first");
        break;
      case "diff.last":
        goTo("last");
        break;
      case "reload":
        void reload("both");
        break;
      case "save":
        void saveAll();
        break;
      case "saveAs":
        void save(focusSide, true);
        break;
      case "copy.right":
        void copySection(1);
        break;
      case "copy.left":
        void copySection(2);
        break;
      case "swap":
        void setPaths(tab.right, tab.left);
        break;
      case "find":
        p?.openSearch();
        break;
      case "replace":
        p?.openSearch(true);
        break;
      case "findNext":
        p?.findNext();
        break;
      case "findPrev":
        p?.findPrevious();
        break;
      case "gotoLine":
        p?.gotoLine();
        break;
      case "bookmark.toggle":
        toggleBookmark();
        break;
      case "bookmark.next":
        goToBookmark(1);
        break;
      case "bookmark.prev":
        goToBookmark(-1);
        break;
      default:
        return false;
    }
    return true;
  }

  // --- session -------------------------------------------------------------

  let saveSessionOpen = $state(false);
  /** Set while a loaded view is applied, so it isn't saved straight back. */
  let restoring = false;

  // The view filter and Minor are part of the session.
  $effect(() => {
    const m = mode;
    const mi = minor;
    if (restoring || !id) return;
    void api.setTextView(id, m, mi).catch(() => {});
  });

  async function saveSession(name: string, group: string) {
    await flush();
    const s = await api.saveSession("text", id, name, group);
    app.bind(tab.id, { id: s.id, name: s.name });
    app.toast(`Saved the session “${s.name}”.`, "info");
  }

  // --- rules -------------------------------------------------------------

  /** Re-diffs with a new file type ("" = by name) or replacements. */
  async function changeRules(r: { fileType?: string; replacements?: Replacement[] }): Promise<boolean> {
    if (!id) return false;
    await flush();
    try {
      applyDiff(await api.rediff(id, null, null, null, r));
      return true;
    } catch (e) {
      app.toast(errorText(e));
      return false;
    }
  }

  function openReplacements(side: Side, row: number) {
    let prefill: { left: string; right: string } | null = null;
    if (row >= 0 && panes) {
      const l = panes.lineText(1, row);
      const r = panes.lineText(2, row);
      if (l !== null && r !== null) prefill = guessReplacement(l, r);
      // A selection on the clicked side wins for that side.
      const sel = panes.pane(side).selectedText();
      if (sel && !sel.includes("\n")) {
        prefill = side === 1 ? { left: sel, right: prefill?.right ?? "" } : { left: prefill?.left ?? "", right: sel };
      }
    }
    repDialog = { prefill };
  }

  /** Jumps from a moved line to where it moved to (or from). */
  function goToMoved(side: Side, row: number) {
    const num = panes?.rows[row]?.[side] ?? 0;
    const to = movedPartner(moves, side, num);
    if (!to || !panes) return;
    const target = panes.rowOfLine(other(side), to);
    panes.scrollToRow(target);
    panes.pane(other(side)).view.focus();
  }

  // --- saving -----------------------------------------------------------

  async function save(side: Side, as = false): Promise<boolean> {
    if (!id) return false;
    await flush();
    const name = NAMES[side];
    let path = "";
    if (as) {
      try {
        path = await api.browseSave(`Save the ${name} file as`, info[side - 1]?.path ?? "");
      } catch (e) {
        app.toast(errorText(e));
        return false;
      }
      if (!path) return false;
    }
    try {
      const res = await api.saveText(id, name, path);
      info[side - 1] = res.info;
      dirty[side - 1] = res.dirty;
      delete banners[name];
      if (as) {
        loadedPaths[side - 1] = res.info.path;
        const [l, r] = side === 1 ? [res.info.path, tab.right] : [tab.left, res.info.path];
        loadedPaths = [l, r];
        app.update(tab.id, l, r);
      }
      return true;
    } catch (e) {
      app.toast(errorText(e));
      return false;
    }
  }

  async function saveAll(): Promise<boolean> {
    await flush();
    let ok = true;
    for (const s of [1, 2] as const) if (dirty[s - 1]) ok = (await save(s)) && ok;
    return ok;
  }

  function dirtyNames(): string {
    return ([1, 2] as const)
      .filter((s) => dirty[s - 1])
      .map((s) => info[s - 1]?.name ?? NAMES[s])
      .join(" and ");
  }

  /** Asks before discarding edits; true to go ahead. */
  async function confirmDiscard(what: string, sides: Side[] = [1, 2]): Promise<boolean> {
    await flush();
    if (!sides.some((s) => dirty[s - 1])) return true;
    const c = await app.ask({
      title: `${what}?`,
      message: `${dirtyNames()} ${anyDirtyCount() > 1 ? "have" : "has"} unsaved changes, which will be lost.`,
      buttons: ["Cancel", what],
      primary: "Cancel",
      danger: what,
    });
    return c === what;
  }
  const anyDirtyCount = () => (dirty[0] ? 1 : 0) + (dirty[1] ? 1 : 0);

  async function closeGuard(): Promise<boolean> {
    await flush();
    if (!anyDirty) return true;
    const c = await app.ask({
      title: "Save changes?",
      message: `Save the changes to ${dirtyNames()} before closing?`,
      buttons: ["Cancel", "Don't Save", "Save"],
      primary: "Save",
      danger: "Don't Save",
    });
    if (c === "Save") return saveAll();
    return c === "Don't Save";
  }

  // --- reloading, formats -------------------------------------------------

  async function reload(side: SideName | "both", encoding = "") {
    if (!id) return void load(tab.left, tab.right);
    const sides: Side[] = side === "both" ? [1, 2] : [side === "left" ? 1 : 2];
    if (!(await confirmDiscard(encoding ? "Reopen" : "Reload", sides))) return;
    try {
      const v = await api.reloadText(id, side, encoding);
      if (side === "both") {
        banners = {};
        showView(v);
      } else {
        const s: Side = side === "left" ? 1 : 2;
        delete banners[side];
        info[s - 1] = s === 1 ? v.left : v.right;
        panes?.loadSide(s, s === 1 ? v.leftLines : v.rightLines, v);
        panes?.pane(s).setBookmarks(v.bookmarks.filter((b) => b.side === NAMES[s]).map((b) => b.line));
        applyMeta(v);
      }
    } catch (e) {
      app.toast(errorText(e));
    }
  }

  async function setFormat(side: Side, encoding: string, bom: boolean, eol: string) {
    if (!id) return;
    await flush();
    try {
      const fc = await api.setFormat(id, NAMES[side], encoding, bom, eol);
      info[side - 1] = fc.info;
      if (!panes?.stale()) applyDiff(fc.diff);
      dirty[side - 1] = fc.dirty;
    } catch (e) {
      app.toast(errorText(e));
    }
  }

  // --- paths ------------------------------------------------------------

  async function setPaths(left: string, right: string) {
    if (!(await confirmDiscard("Discard Changes"))) {
      leftPath = tab.left;
      rightPath = tab.right;
      return;
    }
    if (left === tab.left && right === tab.right) void load(left, right);
    else app.update(tab.id, left, right);
  }

  function commit(side: "left" | "right") {
    const l = leftPath.trim();
    const r = rightPath.trim();
    if (side === "left" ? l !== tab.left : r !== tab.right) void setPaths(l, r);
  }

  async function browse(side: "left" | "right") {
    try {
      const start = side === "left" ? tab.left : tab.right;
      const p = await api.browseFile(`Choose the ${side} file`, start);
      if (p) void setPaths(side === "left" ? p : tab.left, side === "right" ? p : tab.right);
    } catch (e) {
      app.toast(errorText(e));
    }
  }

  // --- navigation ---------------------------------------------------------

  function goToHunk(i: number) {
    const h = counted[i];
    if (!h || !panes) return;
    panes.scrollToRow(h[0]);
    cursorRow = h[0];
  }

  function goTo(where: "next" | "prev" | "first" | "last") {
    if (counted.length === 0) return;
    let i = -1;
    if (where === "first") i = 0;
    else if (where === "last") i = counted.length - 1;
    else if (where === "next") i = nextHunk(counted, cursorRow);
    else i = prevHunk(counted, cursorRow < 0 ? 0 : cursorRow);
    if (i >= 0) goToHunk(i);
  }

  // --- copying ------------------------------------------------------------

  async function copySection(from: Side, row = cursorRow) {
    await flush();
    if (!panes) return;
    const h = panes.hunkAtRow(row);
    if (h < 0) return void app.toast("Put the cursor on a difference to copy it.", "info");
    const [s, e] = panes.hunks[h]!;
    report(panes.copyRows(s, e, from), other(from));
  }

  async function copyLine(from: Side, row: number) {
    await flush();
    if (panes && row >= 0) report(panes.copyRows(row, row + 1, from), other(from));
  }

  async function copyAll(from: Side) {
    await flush();
    if (panes) report(panes.copyAll(from), other(from));
  }

  function report(msg: string, to?: Side) {
    if (msg) app.toast(msg, "info");
    // Focus the side that changed, so ⌘Z undoes the copy right away.
    else if (to) panes?.pane(to).view.focus();
  }

  async function pasteReplace(side: Side) {
    try {
      const text = await clipboard.read();
      if (panes) report(panes.replaceAll(side, text), side);
    } catch (e) {
      app.toast(`Couldn't read the clipboard: ${errorText(e)}`);
    }
  }

  // --- alignments and isolations (Phase 4) ----------------------------------

  const cap = (s: string) => s[0]!.toUpperCase() + s.slice(1);

  /** Applies a constraint change: re-diffs, and says if older ones were replaced. */
  function constraintsChanged(replaced = 0) {
    consRev++;
    if (replaced > 0) {
      app.toast(
        replaced === 1
          ? "Replaced an older alignment or isolation that conflicted with the new one."
          : `Replaced ${replaced} older alignments or isolations that conflicted with the new one.`,
        "info",
      );
    }
    void queueRediff(true);
  }

  function startAlign(side: Side, lines: Range) {
    panes?.startAlign(side, lines);
  }

  function finishAlign(side: Side, lines: Range) {
    if (panes) constraintsChanged(panes.finishAlign(side, lines));
  }

  function isolate(side: Side, lines: Range) {
    if (panes) constraintsChanged(panes.isolate(side, lines));
  }

  function removeConstraint(cid: number) {
    panes?.removeConstraint(cid);
    constraintsChanged();
  }

  function clearConstraints() {
    panes?.clearConstraints();
    constraintsChanged();
  }

  let consSummary = $derived.by(() => {
    void consRev;
    void rev;
    if (!panes) return { pending: "", text: "" };
    const p = panes.pending;
    const pending = p
      ? `Align With: right-click ${p.lines[0] === p.lines[1] ? "a line" : "the lines"} on the ${p.side === 1 ? "right" : "left"} side and choose Align With (Esc cancels).`
      : "";
    const a = panes.cons.anchors.length;
    const i = panes.cons.isolations.length;
    const parts = [];
    if (a) parts.push(`${a} alignment${a === 1 ? "" : "s"}`);
    if (i) parts.push(`${i} isolation${i === 1 ? "" : "s"}`);
    return { pending, text: parts.join(" · ") };
  });

  function constraintItems(side: Side, t: MenuTarget): MenuEntry[] {
    const pn = panes!;
    const usable = !!id && !t.onGap && !t.empty;
    const why = !id ? "Not available for binary files" : t.onGap ? "Right-click a line, not a gap" : t.empty ? "The file is empty" : undefined;
    const p = pn.pending;
    const here = describeRange(t.lines);
    const items: MenuEntry[] = [];
    if (p && p.side !== side) {
      items.push({
        label: `Align With ${cap(NAMES[p.side])} ${cap(describeRange(p.lines))}`,
        disabled: !usable,
        title: why,
        action: () => finishAlign(side, t.lines),
      });
    } else {
      items.push({
        label: t.lines[0] === t.lines[1] ? "Align With…" : `Align ${cap(here)} With…`,
        disabled: !usable,
        title: why ?? `Then right-click a line on the ${side === 1 ? "right" : "left"} side`,
        action: () => startAlign(side, t.lines),
      });
    }
    items.push({
      label: t.lines[0] === t.lines[1] ? "Isolate" : `Isolate ${cap(here)}`,
      disabled: !usable,
      title: why ?? "Never pair these lines with anything",
      action: () => isolate(side, t.lines),
    });
    const anchor = usable ? pn.cons.anchorAt(side, t.line) : undefined;
    if (anchor) items.push({ label: "Remove Alignment", action: () => removeConstraint(anchor.id) });
    const iso = usable ? pn.cons.isolationAt(side, t.line) : undefined;
    if (iso) items.push({ label: "Remove Isolation", action: () => removeConstraint(iso.id) });
    if (p) items.push({ label: "Cancel Align With", shortcut: "Esc", action: () => pn.cancelAlign() });
    items.push({
      label: "Clear All Alignments and Isolations",
      disabled: pn.cons.empty,
      action: clearConstraints,
    });
    return items;
  }

  // --- context menu -------------------------------------------------------

  function openMenu(side: Side, e: MouseEvent, row: number, target: MenuTarget) {
    const p = panes!.pane(side);
    const to = other(side);
    const dir = side === 1 ? "Right" : "Left";
    const ro = readOnly[to - 1];
    const inHunk = row >= 0 && panes!.hunkAtRow(row) >= 0;
    const hasSel = !p.view.state.selection.main.empty;
    menu = {
      side,
      x: e.clientX,
      y: e.clientY,
      items: [
        ...constraintItems(side, target),
        "separator",
        {
          label: "Go to Moved Lines",
          disabled: row < 0 || !((panes!.rows[row]?.[3] ?? 0) & FLAG_MOVED),
          title: "These lines moved: jump to their other place",
          action: () => goToMoved(side, row),
        },
        {
          label: replacements.length ? `Replacements (${replacements.length})…` : "Replacement…",
          disabled: !id,
          title: "Treat text on the left as equal to other text on the right",
          action: () => openReplacements(side, row),
        },
        "separator",
        {
          label: `Copy to ${dir}`,
          shortcut: key(side === 1 ? "copy.right" : "copy.left"),
          disabled: !inHunk || ro,
          action: () => void copySection(side, row),
        },
        { label: `Copy Line to ${dir}`, disabled: row < 0 || ro, action: () => void copyLine(side, row) },
        { label: `Copy All to ${dir}`, disabled: ro, action: () => void copyAll(side) },
        "separator",
        {
          label: p.bookmarks().includes(p.cursorLine()) ? "Remove Bookmark" : "Add Bookmark",
          shortcut: key("bookmark.toggle"),
          disabled: !id,
          action: () => toggleBookmark(side),
        },
        { label: "Find…", shortcut: key("find"), action: () => p.openSearch() },
        { label: "Replace…", shortcut: key("replace"), disabled: readOnly[side - 1], action: () => p.openSearch(true) },
        { label: "Go to Line…", shortcut: key("gotoLine"), action: () => p.gotoLine() },
        "separator",
        { label: "Increase Indent", disabled: readOnly[side - 1], action: () => p.indentMore() },
        { label: "Decrease Indent", disabled: readOnly[side - 1], action: () => p.indentLess() },
        "separator",
        {
          label: "Cut",
          shortcut: `${MOD}X`,
          disabled: !hasSel || readOnly[side - 1],
          action: async () => {
            await clipboard.write(p.selectedText());
            p.insert("");
          },
        },
        { label: "Copy", shortcut: `${MOD}C`, disabled: !hasSel, action: () => void clipboard.write(p.selectedText()) },
        {
          label: "Paste",
          shortcut: `${MOD}V`,
          disabled: readOnly[side - 1],
          action: async () => p.insert(await clipboard.read()),
        },
        { label: "Paste to Replace Side", disabled: readOnly[side - 1], action: () => void pasteReplace(side) },
      ],
    };
  }

  // --- overlays (centre strip, overview) --------------------------------

  function updateOverlays() {
    if (!panes) return;
    const g = panes.geom[0];
    const sc = panes.pane(1).view.scrollDOM;
    const n = panes.rows.length;
    if (n === 0) {
      strip = [];
      viewport = [0, 0];
      return;
    }
    const off = docTop(g.view) - sc.scrollTop;
    const [a, b] = g.visibleRows();
    viewport = [a / n, Math.min(1, (b + 1) / n)];
    const items: { i: number; y: number; h: number }[] = [];
    const hunks = panes.hunks;
    for (let i = firstHunkFrom(hunks, a); i < hunks.length && hunks[i]![0] <= b; i++) {
      const h = hunks[i]!;
      if (panes.hidden?.[h[0]]) continue;
      if (h[2] === 1 && !minor) continue;
      const y = g.rowTop(h[0]) + off;
      items.push({ i, y, h: Math.max(lineH, g.rowTop(h[1]) + off - y) });
    }
    strip = items;
  }

  async function stripCopy(i: number, from: Side) {
    await flush();
    const h = panes?.hunks[i];
    if (h && panes) report(panes.copyRows(h[0], h[1], from), other(from));
  }

  // --- details pane -------------------------------------------------------

  let details = $derived.by(() => {
    void rev;
    const row = cursorRow;
    if (!panes || row < 0 || row >= panes.rows.length) return null;
    const r = panes.rows[row]!;
    return { left: panes.lineText(1, row), right: panes.lineText(2, row), ln: r[1], rn: r[2] };
  });

  // --- toggles saved as settings -------------------------------------------

  async function toggle(key: "wordWrap" | "showWhitespace" | "lineDetails") {
    if (!app.settings) return;
    const next = { ...$state.snapshot(app.settings), [key]: !app.settings[key] };
    app.settings = next as typeof app.settings; // apply now; saved below
    try {
      app.settings = await api.saveSettings(next as typeof app.settings);
    } catch (e) {
      app.toast(errorText(e));
    }
  }

  async function setContext(n: number) {
    if (!app.settings || !Number.isFinite(n)) return;
    const next = { ...$state.snapshot(app.settings), contextLines: Math.max(0, Math.min(99, Math.round(n))) };
    app.settings = next as typeof app.settings;
    try {
      app.settings = await api.saveSettings(next as typeof app.settings);
    } catch (e) {
      app.toast(errorText(e));
    }
  }

  // --- lifecycle --------------------------------------------------------

  onMount(() => {
    panes = new TextPanes(
      leftEl!,
      rightEl!,
      {
        edited: onEdited,
        cursor: (side, row) => {
          if (side === focusSide || row >= 0) cursorRow = row;
        },
        focus: (side) => {
          focusSide = side;
          cursorRow = panes!.cursorRow(side);
        },
        viewport: updateOverlays,
        contextMenu: openMenu,
        notice: (text) => app.toast(text, "info"),
        constraints: () => consRev++,
      },
      viewConfig(),
    );
    rev++;
    app.setGuard(tab.id, closeGuard);
    app.setCommands(tab.id, runCommand);

    const zone = (side: "left" | "right") => (paths: string[]) => {
      if (paths.length === 2) void setPaths(paths[0]!, paths[1]!);
      else if (paths.length === 1) void setPaths(side === "left" ? paths[0]! : tab.left, side === "right" ? paths[0]! : tab.right);
      else app.toast(`Drop one or two files, not ${paths.length}.`);
    };
    const offL = dropZone(`left-${tab.id}`, zone("left"));
    const offR = dropZone(`right-${tab.id}`, zone("right"));
    const offChange = onFileChanged((c) => {
      if (c.id === id) banners = { ...banners, [c.side]: c };
    });
    return () => {
      offL();
      offR();
      offChange();
    };
  });

  onDestroy(() => {
    clearTimeout(timer);
    app.setGuard(tab.id, null);
    app.setCommands(tab.id, null);
    if (id) void api.closeText(id);
    panes?.destroy();
    panes = null;
  });

  // Commands come from the app's keymap (runCommand); only Escape, which
  // cancels a pending Align With, is handled here.
  function onKeydown(e: KeyboardEvent) {
    if (active && !menu && !app.question && e.key === "Escape" && panes?.pending) panes.cancelAlign();
  }

  function infoFor(side: Side): FileInfo | null {
    return info[side - 1] ?? null;
  }
  function dirtyAt(side: Side): boolean {
    return dirty[side - 1] ?? false;
  }

  let status = $derived.by(() => {
    void rev;
    if (error || !info[0]) return "";
    if (binary) return identical ? "Binary files are identical" : "Binary files differ";
    const ignored = allHunks.length - counted.length;
    if (counted.length === 0) return identical ? (ignored > 0 ? "Identical, apart from ignored differences" : "Files are identical") : "No differences counted";
    const n = counted.length;
    const pos = currentHunk >= 0 ? `Difference ${currentHunk + 1} of ${n}` : `${n} difference${n === 1 ? "" : "s"}`;
    return ignored > 0 ? `${pos} (+${ignored} ignored)` : pos;
  });

  const FILTERS: { mode: FilterMode; label: string; title: string }[] = [
    { mode: "all", label: "All", title: "Show all lines" },
    { mode: "diffs", label: "Diffs", title: "Show only differences" },
    { mode: "same", label: "Same", title: "Show only lines that are the same" },
    { mode: "context", label: "Context", title: "Show differences with surrounding lines" },
  ];
</script>

<svelte:window onkeydown={onKeydown} />

<div class="compare">
  <div class="paths">
    {#each [1, 2] as const as side (side)}
      {@const name = NAMES[side]}
      <div class="side">
        <div class="pathbar">
          {#if side === 1}
            <input type="text" bind:value={leftPath} use:showEnd={leftPath} spellcheck="false" aria-label="Left file"
              onkeydown={(e) => e.key === "Enter" && commit("left")} onblur={() => commit("left")} />
          {:else}
            <input type="text" bind:value={rightPath} use:showEnd={rightPath} spellcheck="false" aria-label="Right file"
              onkeydown={(e) => e.key === "Enter" && commit("right")} onblur={() => commit("right")} />
          {/if}
          <button onclick={() => browse(name)}>Browse…</button>
          <button
            class="icon lock"
            class:on={readOnly[side - 1]}
            aria-pressed={readOnly[side - 1]}
            title={readOnly[side - 1] ? "Read-only: click to allow editing" : "Editable: click to make read-only"}
            onclick={() => (readOnly[side - 1] = !readOnly[side - 1])}
            disabled={!id || !!info[side - 1]?.converter}>{readOnly[side - 1] ? "🔒" : "🔓"}</button
          >
          <button onclick={() => save(side)} disabled={!id || !!info[side - 1]?.converter || (!dirty[side - 1] && !banners[name]?.deleted)}
            title="Save the {name} file ({key('save')} saves both)">Save</button>
          <button onclick={() => save(side, true)} disabled={!id} title="Save the {name} file under another name">Save As…</button>
        </div>
        <FileInfoBar
          info={infoFor(side)}
          dirty={dirtyAt(side)}
          disabled={!id}
          onconvert={(enc, bom) => setFormat(side, enc, bom, "")}
          onreopen={(enc) => reload(name, enc)}
          oneol={(eol) => setFormat(side, "", infoFor(side)?.bom ?? false, eol)}
          {fileType}
          chosen={fileTypeChosen}
          types={typeNames}
          onfiletype={id ? (name) => void changeRules({ fileType: name }) : undefined}
        />
        {#if banners[name]}
          <div class="banner" role="alert">
            <span>
              {banners[name]!.deleted ? `The ${name} file was deleted or moved.` : `The ${name} file changed on disk.`}
            </span>
            {#if !banners[name]!.deleted}<button onclick={() => reload(name)}>Reload</button>{/if}
            <button onclick={() => delete banners[name]}>Ignore</button>
          </div>
        {/if}
      </div>
    {/each}
  </div>

  <div class="toolbar">
    <div class="group">
      <button onclick={() => goTo("first")} disabled={counted.length === 0} title="First difference ({key('diff.first')})">⤒</button>
      <button onclick={() => goTo("prev")} disabled={counted.length === 0} title="Previous difference ({key('diff.prev')})">↑ Prev</button>
      <button onclick={() => goTo("next")} disabled={counted.length === 0} title="Next difference ({key('diff.next')})">↓ Next</button>
      <button onclick={() => goTo("last")} disabled={counted.length === 0} title="Last difference ({key('diff.last')})">⤓</button>
    </div>
    <div class="group seg" role="radiogroup" aria-label="View filter">
      {#each FILTERS as f (f.mode)}
        <button role="radio" aria-checked={mode === f.mode} class:on={mode === f.mode} title={f.title} onclick={() => (mode = f.mode)}>{f.label}</button>
      {/each}
      {#if mode === "context"}
        <input class="ctx" type="number" min="0" max="99" value={contextLines} aria-label="Context lines"
          onchange={(e) => setContext(+(e.currentTarget as HTMLInputElement).value)} />
      {/if}
      <button class:on={minor} aria-pressed={minor} onclick={() => (minor = !minor)}
        title="Minor: count ignored (unimportant) differences as differences">Minor</button>
    </div>
    <div class="group">
      <button onclick={() => copySection(1)} disabled={!id || currentHunk < 0 && hunkAt(allHunks, cursorRow) < 0} title="Copy this difference to the right ({key('copy.right')})">Copy →</button>
      <button onclick={() => copySection(2)} disabled={!id || currentHunk < 0 && hunkAt(allHunks, cursorRow) < 0} title="Copy this difference to the left ({key('copy.left')})">← Copy</button>
    </div>
    <div class="group">
      <button class:on={wrap} aria-pressed={wrap} onclick={() => toggle("wordWrap")} title="Wrap long lines">Wrap</button>
      <button class:on={whitespace} aria-pressed={whitespace} onclick={() => toggle("showWhitespace")} title="Show spaces and tabs">¶</button>
      <button class:on={showDetails} aria-pressed={showDetails} onclick={() => toggle("lineDetails")} title="Line details pane">Details</button>
    </div>
    <div class="group">
      <button onclick={() => setPaths(tab.right, tab.left)} title="Swap sides">⇄ Swap</button>
      <button onclick={() => reload("both")} title="Reload both files ({key('reload')})">⟳ Reload</button>
      {#if /\.(csv|tsv|tab)$/i.test(tab.left) && /\.(csv|tsv|tab)$/i.test(tab.right)}
        <button onclick={() => app.open({ kind: "table", left: tab.left, right: tab.right })} title="Compare as tables: rows by key, cell by cell">Open as Table</button>
      {/if}
    </div>
    {#if loading}<span class="muted">Comparing…</span>{/if}
  </div>

  {#if error}
    <div class="message error" role="alert">{error}</div>
  {:else if binary}
    <HexView bind:this={hex} left={tab.left} right={tab.right} />
  {/if}
  <div class="panes" hidden={!!error || binary}>
    <div class="pane" data-drop={`left-${tab.id}`} bind:this={leftEl}></div>
    <div class="strip" aria-label="Copy differences">
      {#each strip as s (s.i)}
        <div class="hunk" style:top="{s.y}px" style:height="{s.h}px">
          <button class="arrow" title="Copy to right" disabled={readOnly[1]} onclick={() => stripCopy(s.i, 1)}>▶</button>
          <button class="arrow" title="Copy to left" disabled={readOnly[0]} onclick={() => stripCopy(s.i, 2)}>◀</button>
        </div>
      {/each}
    </div>
    <div class="pane" data-drop={`right-${tab.id}`} bind:this={rightEl}></div>
    <OverviewMap rows={rowsView} {counted} {minor} {viewport} onjump={(f) => panes?.scrollToFraction(f)} />
  </div>

  {#if showDetails && !error && !binary}
    <LineDetails left={details?.left ?? null} right={details?.right ?? null} leftNum={details?.ln ?? 0} rightNum={details?.rn ?? 0} {tabWidth} />
  {/if}

  <footer class="status" role="status" aria-live="polite">
    {#if consSummary.pending}
      <span class="pending">{consSummary.pending}</span>
    {:else}
      <span>
        {status}
        {#if moves.length && !binary && !error}
          <span class="cons">· {moves.length} moved {moves.length === 1 ? "block" : "blocks"}</span>
        {/if}
        {#if replacements.length && !binary && !error}
          <span class="cons">· {replacements.length} {replacements.length === 1 ? "replacement" : "replacements"}
            <button class="link" onclick={() => (repDialog = { prefill: null })}>Edit</button></span>
        {/if}
        {#if consSummary.text && !binary && !error}
          <span class="cons">· {consSummary.text} <button class="link" onclick={clearConstraints} title="Clear all alignments and isolations">Clear</button></span>
        {/if}
      </span>
    {/if}
    <span class="muted">
      {#if info[0] && !binary && !error}{algorithm} · {diffMillis.toFixed(1)} ms ·{/if}
      {#if tab.title}<span title="Changes are saved in this session">Session: {tab.title}</span>{/if}
      <button class="link" disabled={!id} onclick={() => (saveSessionOpen = true)}
        title="Save this comparison, with its alignments, rules and view, as a named session">{tab.title ? "Save As…" : "Save Session…"}</button>
    </span>
  </footer>
</div>

{#if saveSessionOpen}
  <SessionDialog title="Save Session As" ok="Save" name={tab.title ?? tabTitle(tab)} onsubmit={saveSession} onclose={() => (saveSessionOpen = false)} />
{/if}
{#if repDialog}
  <ReplacementsDialog list={replacements} prefill={repDialog.prefill}
    onapply={(list) => changeRules({ replacements: list })} onclose={() => (repDialog = null)} />
{/if}
{#if menu}
  <ContextMenu
    x={menu.x}
    y={menu.y}
    items={menu.items}
    onclose={() => {
      // Back to the pane, so ⌘Z or typing works right after a menu action.
      const side = menu?.side;
      menu = null;
      if (side) panes?.pane(side).view.focus();
    }}
  />
{/if}

<style>
  .compare {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
  }
  .paths {
    display: grid;
    grid-template-columns: 1fr 1fr;
    border-bottom: 1px solid var(--border);
  }
  .side {
    padding: 6px 8px;
    min-width: 0;
  }
  .side + .side {
    border-left: 1px solid var(--border);
  }
  .pathbar {
    display: flex;
    gap: 6px;
  }
  .pathbar input {
    flex: 1;
    min-width: 0;
  }
  .lock {
    width: 30px;
  }
  .banner {
    display: flex;
    align-items: center;
    gap: 8px;
    margin-top: 6px;
    padding: 4px 8px;
    border-radius: 6px;
    background: var(--left-only);
    border: 1px solid var(--accent);
  }
  .banner span {
    flex: 1;
  }
  .toolbar {
    display: flex;
    flex-wrap: wrap;
    gap: 10px;
    align-items: center;
    padding: 6px 8px;
    border-bottom: 1px solid var(--border);
  }
  .group {
    display: flex;
    gap: 4px;
    align-items: center;
  }
  .seg button.on,
  .group button.on {
    background: var(--accent);
    border-color: var(--accent);
    color: var(--accent-fg);
  }
  .ctx {
    width: 52px;
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: 6px;
    padding: 3px 6px;
  }
  .muted {
    color: var(--muted);
  }
  .panes {
    flex: 1;
    min-height: 0;
    display: grid;
    grid-template-columns: 1fr 30px 1fr auto;
  }
  .panes[hidden] {
    display: none;
  }
  .pane {
    min-width: 0;
    min-height: 0;
  }
  .strip {
    position: relative;
    overflow: hidden;
    background: var(--bg-alt);
    border-left: 1px solid var(--border);
    border-right: 1px solid var(--border);
  }
  .hunk {
    position: absolute;
    left: 0;
    right: 0;
    display: flex;
    justify-content: center;
    align-items: flex-start;
    border-top: 1px solid var(--border);
    border-bottom: 1px solid var(--border);
    background: var(--changed);
  }
  .arrow {
    padding: 0;
    width: 14px;
    height: var(--line-h);
    border: none;
    background: transparent;
    font-size: 9px;
    color: var(--fg);
    line-height: var(--line-h);
  }
  .arrow:hover:not(:disabled) {
    color: var(--accent);
    background: transparent;
  }
  .message {
    flex: 1;
    padding: 24px;
    color: var(--muted);
  }
  .message.error {
    color: var(--danger);
    user-select: text;
  }
  .pending {
    color: var(--accent);
    font-weight: 600;
  }
  .cons {
    color: var(--muted);
  }
  button.link {
    border: none;
    background: none;
    padding: 0 2px;
    color: var(--accent);
    font-size: inherit;
    text-decoration: underline;
  }
  .status {
    display: flex;
    justify-content: space-between;
    padding: 4px 8px;
    border-top: 1px solid var(--border);
    color: var(--fg);
    font-size: 12px;
    font-variant-numeric: tabular-nums;
  }
</style>
