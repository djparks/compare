<script lang="ts">
  // A folder comparison: both trees side by side, with filters, file
  // operations and Align With.
  import { onDestroy, onMount, tick } from "svelte";
  import { showEnd } from "../lib/actions";
  import { api } from "../lib/api";
  import { dropZone } from "../lib/drop";
  import {
    FOLDER_FILTERS,
    allFolders,
    describeActions,
    expandDifferences,
    filterRows,
    hasSide,
    joinPath,
    parentIndex,
    rangeOf,
    statusLabel,
    statusMark,
    summarize,
    topmost,
    visibleRows,
    type FolderFilter,
  } from "../lib/foldertree";
  import { FolderSession, report } from "../lib/foldersession.svelte";
  import { formatDateTime, formatSize } from "../lib/format";
  import type { MenuEntry } from "../lib/menu";
  import { app, errorText } from "../lib/state.svelte";
  import { tabTitle, type CompareTab } from "../lib/tabs";
  import type { ApplyOptions, FolderAction, FolderMethod, FolderOptions, FolderRow, SideName } from "../lib/types";
  import ContextMenu from "./ContextMenu.svelte";
  import FolderOptionsDialog from "./FolderOptions.svelte";
  import ProgressOverlay from "./ProgressOverlay.svelte";
  import SessionDialog from "./SessionDialog.svelte";

  let { tab, active }: { tab: CompareTab; active: boolean } = $props();

  const ROW_H = 22;
  const SIDES: SideName[] = ["left", "right"];
  const other = (s: SideName): SideName => (s === "left" ? "right" : "left");
  const isMac = navigator.platform.toLowerCase().includes("mac");

  const s = new FolderSession("folder");
  let leftPath = $state("");
  let rightPath = $state("");

  // --- view state ---------------------------------------------------------
  let filter = $state<FolderFilter>("all");
  let expanded = $state.raw<Set<string>>(new Set());
  let selected = $state.raw<Set<string>>(new Set());
  // The cursor follows its item (by key) when rows are added, removed or
  // filtered; `cursor` is its position in `visible` (-1: none or hidden).
  let cursorKey = $state("");
  let anchor = -1;
  let side = $state<SideName>("left");
  let pending = $state<{ key: string; side: SideName; name: string } | null>(null);
  let menu = $state<{ x: number; y: number; items: MenuEntry[] } | null>(null);
  let optionsOpen = $state(false);
  let listEl = $state<HTMLDivElement>();
  let scrollTop = $state(0);
  let listH = $state(400);

  let view = $derived(s.view);
  let rows = $derived(view?.rows ?? []);
  let keep = $derived(filterRows(rows, filter));
  let visible = $derived(visibleRows(rows, keep, expanded));
  let byKey = $derived(new Map(rows.map((r, i) => [r.key, i])));
  let cursor = $derived(cursorKey ? visible.indexOf(byKey.get(cursorKey) ?? -1) : -1);
  let first = $derived(Math.max(0, Math.floor(scrollTop / ROW_H) - 5));
  let last = $derived(Math.min(visible.length, Math.ceil((scrollTop + listH) / ROW_H) + 5));
  let aligned = $derived(rows.filter((r) => r.aligned).length);

  // --- loading ------------------------------------------------------------
  // Reload only when the paths change (binding the tab to a session, say,
  // replaces the tab object without changing them).
  let loadedPaths = ["", ""];
  $effect(() => {
    const l = tab.left;
    const r = tab.right;
    if (l === loadedPaths[0] && r === loadedPaths[1]) return;
    loadedPaths = [l, r];
    leftPath = l;
    rightPath = r;
    void load(l, r);
  });

  // The Rules method uses the text compare options: rescan when they change.
  let seenSettingsRev = app.settingsRev;
  $effect(() => {
    const rev = app.settingsRev;
    if (rev === seenSettingsRev) return;
    seenSettingsRev = rev;
    if (view?.options.method === "rules") void rescan();
  });

  async function load(l: string, r: string) {
    restoring = true;
    if (!(await s.open(l, r, tab.session ?? ""))) {
      restoring = false;
      return;
    }
    const o = s.opened!;
    restoring = true;
    filter = (FOLDER_FILTERS.some((f) => f.mode === o.filter) ? o.filter : "all") as FolderFilter;
    queueMicrotask(() => (restoring = false));
    app.bind(tab.id, o.session ? { id: o.session.id, name: o.session.name } : null);
    const v = await s.scan();
    if (v) resetView();
  }

  // --- session -------------------------------------------------------------
  let saveSessionOpen = $state(false);
  // True until the session's filter is restored, so the default filter
  // isn't saved over it when the comparison opens.
  let restoring = true;

  // The tree filter is part of the session.
  $effect(() => {
    const f = filter;
    if (restoring || !s.id) return;
    void api.setFolderFilter(s.id, f).catch(() => {});
  });

  async function saveSession(name: string, group: string) {
    const x = await api.saveSession("folder", s.id, name, group);
    app.bind(tab.id, { id: x.id, name: x.name });
    app.toast(`Saved the session “${x.name}”.`, "info");
  }

  function resetView() {
    expanded = expandDifferences(rows);
    selected = new Set();
    cursorKey = "";
    pending = null;
  }

  async function rescan(opts: FolderOptions | null = null) {
    await s.scan(opts);
    pruneSelection();
  }

  /** Keeps the selection to rows that still exist after a refresh. */
  function pruneSelection() {
    selected = new Set([...selected].filter((k) => byKey.has(k)));
    if (cursorKey && !byKey.has(cursorKey)) cursorKey = "";
  }

  onMount(() => {
    const offs = SIDES.map((name) =>
      dropZone(`folder-${name}-${tab.id}`, (paths) => {
        if (paths.length !== 1) return app.toast("Drop one folder on a side.");
        setPaths(name === "left" ? paths[0]! : tab.left, name === "right" ? paths[0]! : tab.right);
      }),
    );
    const ro = new ResizeObserver(() => (listH = listEl?.clientHeight ?? listH));
    if (listEl) ro.observe(listEl);
    return () => {
      offs.forEach((f) => f());
      ro.disconnect();
    };
  });

  onMount(() => {
    app.setCommands(tab.id, runCommand);
    return () => app.setCommands(tab.id, null);
  });
  onDestroy(() => s.close());

  function setPaths(l: string, r: string) {
    if (l === tab.left && r === tab.right) void rescan();
    else app.update(tab.id, l, r);
  }

  function commit(which: SideName) {
    const l = leftPath.trim();
    const r = rightPath.trim();
    if (which === "left" ? l !== tab.left : r !== tab.right) setPaths(l, r);
  }

  async function browse(which: SideName) {
    try {
      const p = await api.browseFolder(`Choose the ${which} folder`, which === "left" ? tab.left : tab.right);
      if (p) setPaths(which === "left" ? p : tab.left, which === "right" ? p : tab.right);
    } catch (e) {
      app.toast(errorText(e));
    }
  }

  // --- selection and navigation -------------------------------------------
  function rowAt(pos: number): FolderRow | undefined {
    const i = visible[pos];
    return i === undefined ? undefined : rows[i];
  }

  function selectedRows(): FolderRow[] {
    return [...selected].map((k) => rows[byKey.get(k) ?? -1]).filter((r): r is FolderRow => !!r);
  }

  function select(pos: number, e?: { shiftKey: boolean; metaKey: boolean; ctrlKey: boolean }) {
    const r = rowAt(pos);
    if (!r) return;
    if (e?.shiftKey && anchor >= 0) {
      selected = new Set(rangeOf(visible, anchor, pos).map((i) => rows[i]!.key));
    } else if (e && (isMac ? e.metaKey : e.ctrlKey)) {
      const next = new Set(selected);
      if (next.has(r.key)) next.delete(r.key);
      else next.add(r.key);
      selected = next;
      anchor = pos;
    } else {
      selected = new Set([r.key]);
      anchor = pos;
    }
    cursorKey = r.key;
    scrollIntoView(pos);
  }

  function scrollIntoView(pos: number) {
    if (!listEl) return;
    const top = pos * ROW_H;
    if (top < listEl.scrollTop) listEl.scrollTop = top;
    else if (top + ROW_H > listEl.scrollTop + listEl.clientHeight) listEl.scrollTop = top + ROW_H - listEl.clientHeight;
  }

  function toggle(r: FolderRow, open = !expanded.has(r.key)) {
    const next = new Set(expanded);
    if (open) next.add(r.key);
    else next.delete(r.key);
    expanded = next;
  }

  function clickRow(e: MouseEvent, pos: number, which: SideName) {
    side = which;
    select(pos, e);
    listEl?.focus();
  }

  function openRow(r: FolderRow) {
    if (r.dir) return toggle(r);
    if (!view) return;
    if (!r.left || !r.right) {
      app.toast(`${r.name} is only on the ${r.left ? "left" : "right"}; there's nothing to compare it with.`, "info");
      return;
    }
    // Files open from the folders compared (an archive's extraction folder).
    app.open({ kind: "text", left: joinPath(view.roots[0] || view.left, r.left.path), right: joinPath(view.roots[1] || view.right, r.right.path) });
  }

  function onListKey(e: KeyboardEvent) {
    if (menu || app.question) return;
    const r = rowAt(cursor);
    const mod = isMac ? e.metaKey : e.ctrlKey;
    switch (e.key) {
      case "ArrowDown":
        e.preventDefault();
        select(Math.min(visible.length - 1, cursor + 1), e);
        break;
      case "ArrowUp":
        e.preventDefault();
        select(Math.max(0, cursor - 1), e);
        break;
      case "Home":
        e.preventDefault();
        select(0, e);
        break;
      case "End":
        e.preventDefault();
        select(visible.length - 1, e);
        break;
      case "ArrowRight":
        e.preventDefault();
        if (r?.dir && !expanded.has(r.key)) toggle(r, true);
        else if (r?.dir) select(cursor + 1);
        break;
      case "ArrowLeft": {
        e.preventDefault();
        if (r?.dir && expanded.has(r.key)) toggle(r, false);
        else if (r) {
          const p = parentIndex(rows, visible[cursor]!);
          if (p >= 0) select(visible.indexOf(p));
        }
        break;
      }
      case "Enter":
        e.preventDefault();
        if (r) openRow(r);
        break;
      case "Delete":
      case "Backspace":
        if (e.key === "Delete" || mod) {
          e.preventDefault();
          void remove(side);
        }
        break;
      case "a":
        if (mod) {
          e.preventDefault();
          selected = new Set(visible.map((i) => rows[i]!.key));
        }
        break;
      case "Escape":
        if (pending) {
          e.preventDefault();
          pending = null;
        }
        break;
      case "ContextMenu":
      case "F10":
        if (e.key === "ContextMenu" || e.shiftKey) {
          e.preventDefault();
          void menuAtCursor();
        }
        break;
    }
  }

  /** Runs a keyboard command (see lib/keymap.ts); false when it doesn't apply here. */
  function runCommand(cmd: string): boolean {
    if (menu || optionsOpen) return false;
    switch (cmd) {
      case "reload":
        void rescan();
        return true;
      case "copy.right":
        void copy("left");
        return true;
      case "copy.left":
        void copy("right");
        return true;
      case "swap":
        setPaths(tab.right, tab.left);
        return true;
      case "diff.next":
      case "diff.prev":
      case "diff.first":
      case "diff.last":
        goToDifference(cmd);
        return true;
    }
    return false;
  }

  /** Selects the next/previous/first/last visible file that differs. */
  function goToDifference(cmd: string) {
    const differs = (pos: number) => {
      const r = rowAt(pos);
      return !!r && !r.dir && r.status !== "same" && r.status !== "unimportant";
    };
    const n = visible.length;
    let pos = -1;
    if (cmd === "diff.first") for (let i = 0; i < n && pos < 0; i++) pos = differs(i) ? i : -1;
    else if (cmd === "diff.last") for (let i = n - 1; i >= 0 && pos < 0; i--) pos = differs(i) ? i : -1;
    else if (cmd === "diff.next") for (let i = cursor + 1; i < n && pos < 0; i++) pos = differs(i) ? i : -1;
    else for (let i = (cursor < 0 ? n : cursor) - 1; i >= 0 && pos < 0; i--) pos = differs(i) ? i : -1;
    if (pos >= 0) {
      select(pos);
      listEl?.focus();
    }
  }

  /** Opens the context menu for the cursor row (keyboard access). */
  async function menuAtCursor() {
    if (cursor < 0) select(0);
    await tick();
    const el = listEl?.querySelector<HTMLElement>(`.row.cursor .cells.${side}`);
    const rect = el?.getBoundingClientRect();
    if (!rect) return;
    openMenu(new MouseEvent("contextmenu", { clientX: rect.left + 24, clientY: rect.bottom }), cursor, side);
  }

  // --- operations ---------------------------------------------------------
  function applyOptions(): ApplyOptions {
    const d = app.settings?.sync;
    return { trash: d?.trash ?? true, preserveTimes: d?.preserveTimes ?? true, preservePerms: d?.preservePerms ?? false };
  }

  function keysOn(which: SideName): string[] {
    return topmost(selectedRows().filter((r) => hasSide(r, which)).map((r) => r.key));
  }

  function plural(n: number, one: string, many = `${one}s`) {
    return `${n.toLocaleString()} ${n === 1 ? one : many}`;
  }

  async function copy(from: SideName, dest = "") {
    const keys = keysOn(from);
    if (keys.length === 0) return;
    const req = dest
      ? ({ op: "copy-to", keys, side: from, dest } as const)
      : ({ op: "copy", keys, side: from } as const);
    const plan = await s.run("Planning the copy", () => api.folderPlan(s.id, req), false);
    if (!plan) return;
    if (plan.actions.length === 0) {
      app.toast("Nothing to copy: the selection is already the same on both sides.", "info");
      return;
    }
    const d = describeActions(plan.actions);
    const where = dest ? dest : `the ${other(from)}`;
    let msg = `Copy ${plural(d.copies, "file")} (${formatSize(d.bytes)})`;
    if (d.folders) msg += ` and create ${plural(d.folders, "folder")}`;
    msg += ` to ${where}?`;
    if (d.overwrites) msg += `\n${plural(d.overwrites, "file")} there will be replaced.`;
    const buttons = d.overwrites ? ["Cancel", "Skip Existing", "Replace"] : ["Cancel", "Copy"];
    const choice = await app.ask({ title: dest ? "Copy to folder" : `Copy to ${other(from)}`, message: msg, buttons, primary: buttons[buttons.length - 1] });
    if (!choice || choice === "Cancel") return;
    const actions = choice === "Skip Existing" ? plan.actions.filter((a) => !a.overwrite) : plan.actions;
    await s.apply(actions, applyOptions(), dest ? "Copy to folder" : `Copy to ${other(from)}`);
    pruneSelection();
  }

  async function copyTo(from: SideName) {
    try {
      const dest = await api.browseFolder(`Copy the ${from} items to…`, "");
      if (dest) await copy(from, dest);
    } catch (e) {
      app.toast(errorText(e));
    }
  }

  async function remove(which: SideName) {
    const keys = keysOn(which);
    if (keys.length === 0) return;
    const plan = await s.run("Planning", () => api.folderPlan(s.id, { op: "delete", keys, side: which }), false);
    if (!plan || plan.actions.length === 0) return;
    const names = plan.actions.map((a) => a.rel + (a.dir ? "/" : ""));
    const folders = plan.actions.filter((a) => a.dir).length;
    const choice = await app.ask({
      title: `Delete on the ${which}`,
      message: `Delete ${plural(plan.actions.length, "item")} from the ${which}?${folders ? ` Folders are deleted with everything in them, including hidden and excluded items.` : ""}`,
      detail: names.slice(0, 30).join("\n") + (names.length > 30 ? `\n…and ${names.length - 30} more` : ""),
      buttons: ["Cancel", "Delete Permanently", "Move to Trash"],
      primary: "Move to Trash",
      danger: "Delete Permanently",
    });
    if (!choice || choice === "Cancel") return;
    const trash = choice === "Move to Trash";
    const res = await s.apply(plan.actions, { ...applyOptions(), trash }, "Delete", true);
    if (!res) return;
    const noTrash = res.outcomes.filter((o) => o.err && /trash/i.test(o.err));
    if (trash && noTrash.length > 0) {
      const again = await app.ask({
        title: "Couldn't move to the trash",
        message: `${plural(noTrash.length, "item")} can't be moved to the trash here. Delete ${noTrash.length === 1 ? "it" : "them"} permanently?`,
        detail: noTrash.map((o) => o.action.rel).join("\n"),
        buttons: ["Keep", "Delete Permanently"],
        danger: "Delete Permanently",
      });
      if (again === "Delete Permanently") {
        await s.apply(noTrash.map((o) => o.action as FolderAction), { ...applyOptions(), trash: false }, "Delete");
      }
    } else await report(res, "Delete");
    pruneSelection();
  }

  async function rename(r: FolderRow, which: SideName) {
    const it = which === "left" ? r.left : r.right;
    if (!it) return;
    const name = await app.prompt({ title: `Rename on the ${which}`, message: `New name for ${it.name}:`, value: it.name, ok: "Rename" });
    if (!name || name === it.name) return;
    await s.update("Renaming", () => api.folderRename(s.id, which, r.key, name));
    pruneSelection();
  }

  async function makeFolder(r: FolderRow | undefined, which: SideName) {
    // Inside the selected folder, or next to the selected file.
    let parentKey = "";
    if (r) {
      if (r.dir && hasSide(r, which)) parentKey = r.key;
      else {
        const p = parentIndex(rows, byKey.get(r.key)!);
        if (p >= 0) parentKey = rows[p]!.key;
      }
    }
    const parent = parentKey ? rows[byKey.get(parentKey)!] : undefined;
    if (parent && !hasSide(parent, which)) {
      app.toast(`${parent.name} doesn't exist on the ${which}; copy it there first.`);
      return;
    }
    const name = await app.prompt({
      title: `New folder on the ${which}`,
      message: `Create a folder in ${parent ? parent.name : "the top folder"}:`,
      value: "untitled folder",
      ok: "Create",
    });
    if (!name) return;
    if (await s.update("Creating the folder", () => api.folderMakeDir(s.id, which, parentKey, name))) {
      if (parent) toggle(parent, true);
    }
  }

  async function touch(which: SideName, mode: "now" | "other") {
    const keys = selectedRows()
      .filter((r) => hasSide(r, which) && (mode === "now" || hasSide(r, other(which))))
      .map((r) => r.key);
    if (keys.length) await s.update("Setting times", () => api.folderTouch(s.id, which, keys, mode));
  }

  async function alignWith(r: FolderRow, which: SideName) {
    if (!pending) return;
    const [l, rt] = which === "right" ? [pending.key, r.key] : [r.key, pending.key];
    pending = null;
    await s.update("Aligning", () => api.folderAlign(s.id, l, rt));
  }

  async function unalign(key: string) {
    await s.update("Removing the alignment", () => api.folderUnalign(s.id, key));
  }

  function setMethod(m: FolderMethod) {
    if (view && m !== view.options.method) void rescan({ ...$state.snapshot(view.options), method: m } as FolderOptions);
  }

  // --- context menu -------------------------------------------------------
  function openMenu(e: MouseEvent, pos: number, which: SideName) {
    e.preventDefault();
    const r = rowAt(pos);
    if (!r) return;
    side = which;
    if (!selected.has(r.key)) select(pos);
    else cursorKey = r.key;
    const sel = selectedRows();
    const single = sel.length === 1 ? sel[0] : undefined;
    const on = (w: SideName) => sel.some((x) => hasSide(x, w));
    const it = which === "left" ? r.left : r.right;
    const Side = which === "left" ? "Left" : "Right";
    const items: MenuEntry[] = [
      {
        label: r.dir ? (expanded.has(r.key) ? "Collapse" : "Expand") : "Compare Files",
        shortcut: "↵",
        disabled: !single || (!r.dir && !(r.left && r.right)),
        action: () => openRow(r),
      },
      "separator",
      { label: "Copy to Right", disabled: !on("left") || ro("right"), title: roWhy("right"), action: () => void copy("left") },
      { label: "Copy to Left", disabled: !on("right") || ro("left"), title: roWhy("left"), action: () => void copy("right") },
      { label: `Copy ${Side} to Folder…`, disabled: !on(which), action: () => void copyTo(which) },
      "separator",
      { label: `Delete on ${Side}…`, shortcut: isMac ? "⌘⌫" : "Del", disabled: !on(which) || ro(which), title: roWhy(which), action: () => void remove(which) },
      { label: `Rename on ${Side}…`, disabled: !single || !it || ro(which), title: roWhy(which), action: () => void rename(r, which) },
      { label: `New Folder on ${Side}…`, disabled: ro(which), title: roWhy(which), action: () => void makeFolder(single, which) },
      { label: `Set ${Side} Time to Now`, disabled: !on(which) || ro(which), title: roWhy(which), action: () => void touch(which, "now") },
      {
        label: `Set ${Side} Time from ${which === "left" ? "Right" : "Left"}`,
        disabled: !sel.some((x) => x.left && x.right) || ro(which),
        title: roWhy(which),
        action: () => void touch(which, "other"),
      },
      "separator",
    ];
    if (pending && pending.side !== which) {
      items.push({
        label: `Align With “${pending.name}”`,
        disabled: !single || !it,
        action: () => void alignWith(r, which),
      });
    } else {
      items.push({
        label: "Align With…",
        disabled: !single || !it,
        title: "Pair this item with one of a different name on the other side",
        action: () => (pending = { key: r.key, side: which, name: it!.name }),
      });
    }
    items.push(
      { label: "Remove Alignment", disabled: !r.aligned, action: () => void unalign(r.key) },
      { label: "Clear All Alignments", disabled: aligned === 0, action: () => void unalign("") },
      "separator",
      { label: "Expand All", action: () => (expanded = allFolders(rows)) },
      { label: "Collapse All", action: () => (expanded = new Set()) },
    );
    menu = { x: e.clientX, y: e.clientY, items };
  }

  /** Whether a side is read-only (an archive), and why, for menus. */
  function ro(which: SideName): boolean {
    return !!view?.readOnly[which === "left" ? 0 : 1];
  }
  function roWhy(which: SideName): string | undefined {
    return ro(which) ? `The ${which} side is an archive, which is read-only` : undefined;
  }

  function itemTitle(r: FolderRow, which: SideName): string {
    const it = which === "left" ? r.left : r.right;
    if (!it) return "";
    let t = `${it.path}\n${statusLabel(r)}`;
    if (it.link) t += `\nLink to ${it.link}`;
    if (it.err) t += `\n${it.err}`;
    if (r.counts) t += `\n${summarize(r.counts)}`;
    return t;
  }
</script>


<div class="folder">
  <div class="paths">
    {#each SIDES as which (which)}
      <div class="side" data-drop={`folder-${which}-${tab.id}`}>
        {#if which === "left"}
          <input type="text" bind:value={leftPath} use:showEnd={leftPath} spellcheck="false" aria-label="Left folder"
            onkeydown={(e) => e.key === "Enter" && commit("left")} onblur={() => commit("left")} />
        {:else}
          <input type="text" bind:value={rightPath} use:showEnd={rightPath} spellcheck="false" aria-label="Right folder"
            onkeydown={(e) => e.key === "Enter" && commit("right")} onblur={() => commit("right")} />
        {/if}
        {#if view?.readOnly[which === "left" ? 0 : 1]}<span class="badge" title="An archive, compared as a folder; read-only">archive</span>{/if}
        <button onclick={() => browse(which)} title="Choose a folder">Folder…</button>
      </div>
    {/each}
  </div>

  <div class="toolbar">
    <div class="group">
      <button onclick={() => rescan()} title="Compare again ({app.keymap.label('reload')})">⟳ Rescan</button>
    </div>
    <div class="group seg" role="radiogroup" aria-label="Show">
      {#each FOLDER_FILTERS as f (f.mode)}
        <button role="radio" aria-checked={filter === f.mode} class:on={filter === f.mode} title={f.title} onclick={() => (filter = f.mode)}>{f.label}</button>
      {/each}
    </div>
    <div class="group">
      <button onclick={() => (expanded = allFolders(rows))} title="Expand all folders">Expand</button>
      <button onclick={() => (expanded = new Set())} title="Collapse all folders">Collapse</button>
    </div>
    <div class="group">
      <button onclick={() => copy("left")} disabled={!selected.size || ro("right")} title={roWhy("right") ?? `Copy the selection to the right (${app.keymap.label("copy.right")})`}>Copy →</button>
      <button onclick={() => copy("right")} disabled={!selected.size || ro("left")} title={roWhy("left") ?? `Copy the selection to the left (${app.keymap.label("copy.left")})`}>← Copy</button>
    </div>
    <div class="group">
      <label class="method">
        Compare
        <select value={view?.options.method ?? "quick"} onchange={(e) => setMethod((e.currentTarget as HTMLSelectElement).value as FolderMethod)} disabled={!view}>
          <option value="quick">Size &amp; time</option>
          <option value="content">Content</option>
          <option value="rules">Content (text rules)</option>
        </select>
      </label>
      <button onclick={() => (optionsOpen = true)} disabled={!view} title="Compare method, times, filters, links">Options…</button>
    </div>
    <div class="group">
      <button onclick={() => setPaths(tab.right, tab.left)} title="Swap sides">⇄ Swap</button>
      <button onclick={() => app.open({ kind: "sync", left: tab.left, right: tab.right })} title="Open a folder sync for these folders">Sync…</button>
    </div>
  </div>

  {#if s.error}
    <div class="message error" role="alert">{s.error}</div>
  {:else}
    <div class="header" aria-hidden="true">
      <div>Name</div><div class="num">Size</div><div>Modified</div><div></div><div>Name</div><div class="num">Size</div><div>Modified</div>
    </div>
    <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
    <div class="list" role="tree" aria-label="Folder comparison" aria-multiselectable="true" tabindex="0" bind:this={listEl}
      onscroll={() => (scrollTop = listEl?.scrollTop ?? 0)} onkeydown={onListKey}>
      {#if view && visible.length === 0}
        <p class="empty">{rows.length === 0 ? "Both folders are empty (or everything is excluded)." : "Nothing matches this filter."}</p>
      {/if}
      <div class="spacer" style:height="{visible.length * ROW_H}px">
        {#each visible.slice(first, last) as ri, k (rows[ri]!.key)}
          {@const r = rows[ri]!}
          {@const pos = first + k}
          <div class="row st-{r.status}" class:sel={selected.has(r.key)} class:cursor={pos === cursor} class:dir={r.dir}
            class:aligned={r.aligned} class:pick={pending?.key === r.key}
            style:top="{pos * ROW_H}px" role="treeitem" aria-selected={selected.has(r.key)} aria-expanded={r.dir ? expanded.has(r.key) : undefined}
            aria-level={r.depth + 1} tabindex="-1"
            ondblclick={() => openRow(r)}>
            {#each SIDES as which (which)}
              {@const it = which === "left" ? r.left : r.right}
              <!-- svelte-ignore a11y_click_events_have_key_events -->
              <div class="cells {which}" class:missing={!it} class:focus={side === which && selected.has(r.key)} role="presentation"
                title={itemTitle(r, which)}
                onclick={(e) => clickRow(e, pos, which)} oncontextmenu={(e) => openMenu(e, pos, which)}>
                <div class="name" style:padding-left="{6 + r.depth * 16}px">
                  {#if it}
                    {#if r.dir}
                      <button class="twisty" tabindex="-1" aria-label={expanded.has(r.key) ? "Collapse" : "Expand"}
                        onclick={(e) => { e.stopPropagation(); toggle(r); }}>{expanded.has(r.key) ? "▾" : "▸"}</button>
                    {:else}<span class="twisty"></span>{/if}
                    <span class="icon">{r.dir ? "📁" : r.link ? "🔗" : "📄"}</span>
                    <span class="label">{it.name}</span>
                    {#if it.err}<span class="err" title={it.err}>⚠</span>{/if}
                  {/if}
                </div>
                <div class="num">{it && !r.dir ? formatSize(it.size) : ""}</div>
                <div class="time" class:newer={r.newer === which}>{it ? formatDateTime(it.modTime) : ""}</div>
              </div>
              {#if which === "left"}
                <div class="mark" title={statusLabel(r)}>{statusMark(r)}</div>
              {/if}
            {/each}
          </div>
        {/each}
      </div>
    </div>
  {/if}

  <footer class="status" role="status" aria-live="polite">
    {#if pending}
      <span class="pending">Right-click an item on the {other(pending.side)} to align with “{pending.name}” (Esc cancels)</span>
    {:else if view}
      <span>
        {summarize(view.totals)}
        {#if selected.size > 1}<span class="muted">· {selected.size} selected</span>{/if}
        {#if aligned}<span class="muted">· {aligned} aligned <button class="link" onclick={() => unalign("")}>Clear</button></span>{/if}
      </span>
    {:else}
      <span class="muted">{s.busy ? "Comparing…" : ""}</span>
    {/if}
    {#if view}
      <span class="muted">
        {view.options.method === "quick" ? "size & time" : view.options.method === "content" ? "content" : "text rules"}
        {#if view.options.flatten}· flattened{/if}
        {#if view.caseInsensitive}· names ignore case{/if}
        · {view.millis} ms
      </span>
    {/if}
    <span class="muted">
      {#if tab.title}<span title="Changes are saved in this session">Session: {tab.title}</span>{/if}
      <button class="link" disabled={!view} onclick={() => (saveSessionOpen = true)}
        title="Save this comparison and its options as a named session">{tab.title ? "Save As…" : "Save Session…"}</button>
    </span>
  </footer>

  {#if s.busy}
    <ProgressOverlay busy={s.busy} oncancel={() => s.cancel()} />
  {/if}
</div>

{#if menu}
  <ContextMenu x={menu.x} y={menu.y} items={menu.items} onclose={() => { menu = null; listEl?.focus(); }} />
{/if}
{#if saveSessionOpen}
  <SessionDialog title="Save Session As" ok="Save" name={tab.title ?? tabTitle(tab)} onsubmit={saveSession} onclose={() => (saveSessionOpen = false)} />
{/if}
{#if optionsOpen && view}
  <FolderOptionsDialog options={view.options} onapply={(o) => void rescan(o)} onclose={() => (optionsOpen = false)} />
{/if}

<style>
  .folder {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
    position: relative;
  }
  .paths {
    display: grid;
    grid-template-columns: 1fr 1fr;
    border-bottom: 1px solid var(--border);
  }
  .side {
    display: flex;
    gap: 6px;
    padding: 6px 8px;
    min-width: 0;
  }
  .side + .side {
    border-left: 1px solid var(--border);
  }
  .side input {
    flex: 1;
    min-width: 0;
  }
  .badge {
    align-self: center;
    font-size: 11px;
    padding: 1px 6px;
    border-radius: 8px;
    border: 1px solid var(--border);
    color: var(--muted);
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
  .seg button.on {
    background: var(--accent);
    border-color: var(--accent);
    color: var(--accent-fg);
  }
  .method {
    display: flex;
    gap: 6px;
    align-items: center;
    color: var(--muted);
  }
  .header,
  .row {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 28px minmax(0, 1fr);
  }
  .header {
    grid-template-columns: minmax(0, 1fr) 72px 136px 28px minmax(0, 1fr) 72px 136px;
    font-size: 12px;
    color: var(--muted);
    border-bottom: 1px solid var(--border);
    background: var(--bg-alt);
    padding: 2px 0;
    scrollbar-gutter: stable;
    overflow: hidden;
  }
  .header > div {
    padding: 0 6px;
  }
  .list {
    flex: 1;
    min-height: 0;
    overflow: auto;
    position: relative;
    scrollbar-gutter: stable;
    outline: none;
  }
  .spacer {
    position: relative;
  }
  .empty {
    position: absolute;
    left: 0;
    right: 0;
    text-align: center;
    color: var(--muted);
  }
  .row {
    position: absolute;
    left: 0;
    right: 0;
    height: 22px;
    line-height: 22px;
    font-size: 13px;
  }
  .cells {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 72px 136px;
    min-width: 0;
    cursor: default;
  }
  .cells > div {
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
  }
  .num {
    text-align: right;
    padding-right: 8px;
    font-variant-numeric: tabular-nums;
  }
  .time {
    padding: 0 6px;
    font-variant-numeric: tabular-nums;
    color: var(--muted);
  }
  .time.newer {
    color: var(--danger);
    font-weight: 600;
  }
  .name {
    display: flex;
    align-items: center;
    gap: 2px;
  }
  .twisty {
    width: 16px;
    flex: none;
    padding: 0;
    border: none;
    background: none;
    font-size: 10px;
    color: var(--muted);
    text-align: center;
    line-height: 22px;
  }
  .icon {
    font-size: 12px;
    flex: none;
    margin-right: 3px;
  }
  .label {
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .err {
    color: var(--danger);
    margin-left: 4px;
  }
  .mark {
    text-align: center;
    color: var(--muted);
    background: var(--bg-alt);
    border-left: 1px solid var(--border);
    border-right: 1px solid var(--border);
  }
  /* Status colours */
  .st-different .cells:not(.missing) {
    background: var(--changed);
  }
  .st-different.dir .cells:not(.missing) {
    background: transparent;
    color: var(--danger);
  }
  .st-different .mark {
    color: var(--danger);
    font-weight: 600;
  }
  .st-left-only .cells.left {
    background: var(--left-only);
  }
  .st-right-only .cells.right {
    background: var(--right-only);
  }
  .st-left-only .mark,
  .st-right-only .mark {
    color: var(--accent);
  }
  .st-unimportant .cells {
    color: var(--muted);
  }
  .st-error .cells {
    color: var(--danger);
  }
  .cells.missing {
    background: repeating-linear-gradient(135deg, transparent 0 5px, color-mix(in srgb, var(--filler) 18%, transparent) 5px 6px);
  }
  .row.aligned .name {
    box-shadow: inset 3px 0 0 var(--anchor);
  }
  .row.pick .cells {
    background: repeating-linear-gradient(135deg, transparent 0 4px, color-mix(in srgb, var(--anchor) 30%, transparent) 4px 7px);
  }
  .row.sel .cells {
    background-color: color-mix(in srgb, var(--accent) 16%, transparent);
  }
  .row.sel .cells.focus {
    background-color: color-mix(in srgb, var(--accent) 32%, transparent);
  }
  .row.cursor {
    outline: 1px dotted var(--accent);
    outline-offset: -1px;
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
  .status {
    display: flex;
    justify-content: space-between;
    gap: 12px;
    padding: 4px 8px;
    border-top: 1px solid var(--border);
    font-size: 12px;
    font-variant-numeric: tabular-nums;
  }
  .muted {
    color: var(--muted);
  }
  .pending {
    color: var(--accent);
    font-weight: 600;
  }
  button.link {
    border: none;
    background: none;
    padding: 0 2px;
    color: var(--accent);
    font-size: inherit;
    text-decoration: underline;
  }
</style>
