<script lang="ts">
  // A table (CSV/TSV) comparison: rows paired by key columns (or by a diff
  // of whole rows), both tables side by side with differing cells marked.
  import { onMount, untrack } from "svelte";
  import { showEnd } from "../lib/actions";
  import { api } from "../lib/api";
  import { app, errorText } from "../lib/state.svelte";
  import { filterTableRows, TABLE_FILTERS, tableSummary, type TableFilter } from "../lib/tablegrid";
  import { tabTitle, type CompareTab } from "../lib/tabs";
  import type { SideName, TableOptions, TableView } from "../lib/types";
  import SessionDialog from "./SessionDialog.svelte";

  let { tab }: { tab: CompareTab } = $props();

  const ROW_H = 22;
  const COL_W = 140;
  const NUM_W = 48;
  const DELIMS: [string, string][] = [
    ["", "Auto"],
    [",", "Comma"],
    ["\t", "Tab"],
    [";", "Semicolon"],
    ["|", "Pipe"],
  ];

  let view = $state<TableView | null>(null);
  let error = $state("");
  let loading = $state(false);
  let filter = $state<TableFilter>("all");
  let keysOpen = $state(false);
  let saveSessionOpen = $state(false);
  let leftPath = $state("");
  let rightPath = $state("");
  let scroller = $state<HTMLDivElement>();
  let scrollTop = $state(0);
  let height = $state(400);
  let cursor = $state(-1); // index into visible

  let opts = $derived(view?.options);
  let cols = $derived(view?.result.columns ?? []);
  let visible = $derived(view ? filterTableRows(view.result.rows, filter) : []);
  let first = $derived(Math.max(0, Math.floor(scrollTop / ROW_H) - 5));
  let last = $derived(Math.min(visible.length, Math.ceil((scrollTop + height) / ROW_H) + 5));
  let halfW = $derived(NUM_W + cols.length * COL_W);
  let keySet = $derived(new Set(opts?.keys ?? []));

  let loaded = ["", ""];
  $effect(() => {
    const l = tab.left;
    const r = tab.right;
    if (l === loaded[0] && r === loaded[1]) return;
    loaded = [l, r];
    leftPath = l;
    rightPath = r;
    untrack(() => void load(null));
  });

  /** Compares, with new options (saved in the session) or the session's. */
  async function load(o: TableOptions | null) {
    loading = true;
    try {
      const v = await api.compareTable(tab.left, tab.right, o, o ? filter : null, tab.session ?? "");
      view = v;
      error = "";
      if (!o) filter = (TABLE_FILTERS.some((f) => f.mode === v.filter) ? v.filter : "all") as TableFilter;
      app.bind(tab.id, v.session ? { id: v.session.id, name: v.session.name } : null);
      if (v.notice) app.toast(v.notice, "info");
    } catch (e) {
      error = errorText(e);
      view = null;
    } finally {
      loading = false;
    }
  }

  function change(patch: Partial<TableOptions>) {
    if (!opts) return;
    void load({ ...$state.snapshot(opts), ...patch } as TableOptions);
  }

  function toggleKey(i: number) {
    if (!opts) return;
    const keys = keySet.has(i) ? opts.keys.filter((k) => k !== i) : [...opts.keys, i].sort((a, b) => a - b);
    change({ keys });
  }

  function setFilter(f: TableFilter) {
    filter = f;
    if (opts) void api.compareTable(tab.left, tab.right, $state.snapshot(opts) as TableOptions, f, tab.session ?? "").catch(() => {});
  }

  function setPaths(l: string, r: string) {
    if (l !== tab.left || r !== tab.right) app.update(tab.id, l, r);
    else void load(null);
  }

  function commit(which: SideName) {
    const l = leftPath.trim();
    const r = rightPath.trim();
    if (which === "left" ? l !== tab.left : r !== tab.right) setPaths(l, r);
  }

  async function browse(which: SideName) {
    try {
      const p = await api.browseFile(`Choose the ${which} table`, which === "left" ? tab.left : tab.right);
      if (p) setPaths(which === "left" ? p : tab.left, which === "right" ? p : tab.right);
    } catch (e) {
      app.toast(errorText(e));
    }
  }

  function cell(side: 0 | 1, rowIdx: number, col: number): string {
    if (!view || rowIdx < 0) return "";
    const t = side === 0 ? view.leftData : view.rightData;
    const c = cols[col]!;
    const i = side === 0 ? c.left : c.right;
    return i < 0 ? "" : (t.rows[rowIdx]?.[i] ?? "");
  }

  function goTo(dir: 1 | -1 | "first" | "last") {
    if (!view) return;
    const differs = (pos: number) => view!.result.rows[visible[pos]!]!.kind !== 0;
    const n = visible.length;
    let pos = -1;
    if (dir === "first") for (let i = 0; i < n && pos < 0; i++) pos = differs(i) ? i : -1;
    else if (dir === "last") for (let i = n - 1; i >= 0 && pos < 0; i--) pos = differs(i) ? i : -1;
    else if (dir === 1) for (let i = cursor + 1; i < n && pos < 0; i++) pos = differs(i) ? i : -1;
    else for (let i = (cursor < 0 ? n : cursor) - 1; i >= 0 && pos < 0; i--) pos = differs(i) ? i : -1;
    if (pos < 0) return;
    cursor = pos;
    if (scroller) scroller.scrollTop = Math.max(0, pos * ROW_H - scroller.clientHeight / 3);
  }

  function runCommand(cmd: string): boolean {
    switch (cmd) {
      case "diff.next":
        goTo(1);
        return true;
      case "diff.prev":
        goTo(-1);
        return true;
      case "diff.first":
        goTo("first");
        return true;
      case "diff.last":
        goTo("last");
        return true;
      case "reload":
        void load(null);
        return true;
      case "swap":
        setPaths(tab.right, tab.left);
        return true;
    }
    return false;
  }

  onMount(() => {
    app.setCommands(tab.id, runCommand);
    return () => app.setCommands(tab.id, null);
  });

  async function saveSession(name: string, group: string) {
    if (!opts) return;
    const x = await api.saveTableSession(tab.left, tab.right, $state.snapshot(opts) as TableOptions, filter, name, group);
    app.bind(tab.id, { id: x.id, name: x.name });
    app.toast(`Saved the session “${x.name}”.`, "info");
  }
</script>

<div class="table-compare">
  <div class="paths">
    {#each ["left", "right"] as const as which (which)}
      <div class="side">
        {#if which === "left"}
          <input type="text" bind:value={leftPath} use:showEnd={leftPath} spellcheck="false" aria-label="Left table"
            onkeydown={(e) => e.key === "Enter" && commit("left")} onblur={() => commit("left")} />
        {:else}
          <input type="text" bind:value={rightPath} use:showEnd={rightPath} spellcheck="false" aria-label="Right table"
            onkeydown={(e) => e.key === "Enter" && commit("right")} onblur={() => commit("right")} />
        {/if}
        <button onclick={() => browse(which)}>Browse…</button>
      </div>
    {/each}
  </div>

  <div class="toolbar">
    <div class="group seg" role="radiogroup" aria-label="Show">
      {#each TABLE_FILTERS as f (f.mode)}
        <button role="radio" aria-checked={filter === f.mode} class:on={filter === f.mode} title={f.title} onclick={() => setFilter(f.mode)}>{f.label}</button>
      {/each}
    </div>
    <div class="group">
      <button onclick={() => goTo(-1)} disabled={!view} title="Previous difference ({app.keymap.label('diff.prev')})">↑ Prev</button>
      <button onclick={() => goTo(1)} disabled={!view} title="Next difference ({app.keymap.label('diff.next')})">↓ Next</button>
    </div>
    {#if opts}
      <div class="group">
        <label>
          Delimiter
          <select value={opts.delimiter} onchange={(e) => change({ delimiter: (e.currentTarget as HTMLSelectElement).value })}>
            {#each DELIMS as [v, l] (v)}<option value={v}>{l}{v === "" && view ? ` (${DELIMS.find((d) => d[0] === view!.leftData.delimiter)?.[1] ?? view.leftData.delimiter})` : ""}</option>{/each}
          </select>
        </label>
        <label class="check"><input type="checkbox" checked={opts.header} onchange={(e) => change({ header: (e.currentTarget as HTMLInputElement).checked, keys: [] })} /> Header row</label>
      </div>
      <div class="group keys">
        <button onclick={() => (keysOpen = !keysOpen)} aria-expanded={keysOpen} title="Columns that identify a row">
          Keys: {opts.keys.length ? opts.keys.map((k) => cols[k]?.name ?? k).join(", ") : "none (rows by order)"} ▾
        </button>
        {#if keysOpen}
          <div class="popover" role="dialog" aria-label="Key columns">
            {#each cols as c, i (i)}
              <label class="check"><input type="checkbox" checked={keySet.has(i)} onchange={() => toggleKey(i)} /> {c.name}</label>
            {/each}
            <button onclick={() => (keysOpen = false)}>Done</button>
          </div>
        {/if}
      </div>
      <div class="group">
        <label class="check"><input type="checkbox" checked={opts.ignoreCase} onchange={(e) => change({ ignoreCase: (e.currentTarget as HTMLInputElement).checked })} /> Ignore case</label>
        <label class="check"><input type="checkbox" checked={opts.trimSpace} onchange={(e) => change({ trimSpace: (e.currentTarget as HTMLInputElement).checked })} /> Trim spaces</label>
      </div>
    {/if}
    <div class="group">
      <button onclick={() => setPaths(tab.right, tab.left)} title="Swap sides">⇄ Swap</button>
      <button onclick={() => app.open({ kind: "text", left: tab.left, right: tab.right })} title="Compare these files as text">Open as Text</button>
    </div>
    {#if loading}<span class="muted">Comparing…</span>{/if}
  </div>

  {#if error}
    <div class="message error" role="alert">{error}</div>
  {:else if view}
    <div class="scroller" bind:this={scroller} bind:clientHeight={height} onscroll={() => (scrollTop = scroller?.scrollTop ?? 0)}>
      <div class="head" style:width="{2 * halfW + 28}px">
        {#each [0, 1] as const as side (side)}
          <div class="half" style:width="{halfW}px">
            <div class="num">#</div>
            {#each cols as c, i (i)}
              <div class="hcell" class:key={keySet.has(i)} class:absent={(side === 0 ? c.left : c.right) < 0} title={c.name}>
                {#if keySet.has(i)}<span class="keymark" aria-label="key">⚿</span>{/if}{c.name}
              </div>
            {/each}
          </div>
          {#if side === 0}<div class="mark"></div>{/if}
        {/each}
      </div>
      <div class="spacer" style:height="{visible.length * ROW_H}px" style:width="{2 * halfW + 28}px">
        {#each visible.slice(first, last) as ri, k (ri)}
          {@const r = view.result.rows[ri]!}
          {@const pos = first + k}
          {@const diff = new Set(r.diff ?? [])}
          <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
          <div class="row k{r.kind}" class:cursor={pos === cursor} style:top="{pos * ROW_H}px" onclick={() => (cursor = pos)}>
            {#each [0, 1] as const as side (side)}
              {@const idx = side === 0 ? r.left : r.right}
              <div class="half" class:missing={idx < 0} style:width="{halfW}px">
                <div class="num">{idx >= 0 ? idx + 1 : ""}</div>
                {#if idx >= 0}
                  {#each cols as _, i (i)}
                    {@const v = cell(side, idx, i)}
                    <div class="cell" class:d={diff.has(i)} title={v}>{v}</div>
                  {/each}
                {/if}
              </div>
              {#if side === 0}<div class="mark">{["=", "≠", "◧", "◨"][r.kind]}</div>{/if}
            {/each}
          </div>
        {/each}
      </div>
      {#if visible.length === 0}<p class="empty">{view.result.rows.length ? "Nothing matches this filter." : "Both tables are empty."}</p>{/if}
    </div>
  {/if}

  <footer class="status" role="status" aria-live="polite">
    <span>{view ? tableSummary(view.result.rows) : ""}</span>
    <span class="muted">
      {#if view}{opts?.keys.length ? "rows by key" : "rows by order"} · {view.millis} ms ·{/if}
      {#if tab.title}<span title="Changes are saved in this session">Session: {tab.title}</span>{/if}
      <button class="link" disabled={!view} onclick={() => (saveSessionOpen = true)}>{tab.title ? "Save As…" : "Save Session…"}</button>
    </span>
  </footer>
</div>

{#if saveSessionOpen}
  <SessionDialog title="Save Session As" ok="Save" name={tab.title ?? tabTitle(tab)} onsubmit={saveSession} onclose={() => (saveSessionOpen = false)} />
{/if}

<style>
  .table-compare {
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
    gap: 6px;
    align-items: center;
  }
  .seg button.on {
    background: var(--accent);
    border-color: var(--accent);
    color: var(--accent-fg);
  }
  label {
    display: flex;
    gap: 4px;
    align-items: center;
  }
  .keys {
    position: relative;
  }
  .popover {
    position: absolute;
    top: 100%;
    left: 0;
    z-index: 10;
    margin-top: 4px;
    padding: 8px 10px;
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: 8px;
    box-shadow: 0 8px 24px rgba(0, 0, 0, 0.2);
    display: flex;
    flex-direction: column;
    gap: 4px;
    max-height: 50vh;
    overflow: auto;
    min-width: 180px;
  }
  .scroller {
    flex: 1;
    min-height: 0;
    overflow: auto;
    position: relative;
    font-size: 12px;
  }
  .head {
    position: sticky;
    top: 0;
    z-index: 2;
    display: flex;
    background: var(--bg-alt);
    border-bottom: 1px solid var(--border);
    font-weight: 600;
  }
  .half {
    display: flex;
    flex: none;
  }
  .num {
    width: 48px;
    flex: none;
    text-align: right;
    padding-right: 6px;
    color: var(--muted);
    font-variant-numeric: tabular-nums;
  }
  .hcell,
  .cell {
    width: 140px;
    flex: none;
    padding: 0 6px;
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
    border-left: 1px solid color-mix(in srgb, var(--border) 60%, transparent);
  }
  .hcell {
    line-height: 24px;
  }
  .hcell.key {
    color: var(--accent);
  }
  .hcell.absent {
    color: var(--muted);
    font-style: italic;
  }
  .keymark {
    margin-right: 4px;
  }
  .mark {
    width: 28px;
    flex: none;
    text-align: center;
    color: var(--muted);
    background: var(--bg-alt);
    border-left: 1px solid var(--border);
    border-right: 1px solid var(--border);
  }
  .spacer {
    position: relative;
  }
  .row {
    position: absolute;
    left: 0;
    height: 22px;
    line-height: 22px;
    display: flex;
    font-family: var(--code-font);
  }
  .row.cursor {
    outline: 1px dotted var(--accent);
    outline-offset: -1px;
  }
  .k1 .mark {
    color: var(--danger);
    font-weight: 600;
  }
  .k2 .half:first-child {
    background: var(--left-only);
  }
  .k3 .half:last-child {
    background: var(--right-only);
  }
  .cell.d {
    background: var(--intra);
  }
  .half.missing {
    background: repeating-linear-gradient(135deg, transparent 0 5px, color-mix(in srgb, var(--filler) 18%, transparent) 5px 6px);
  }
  .empty {
    color: var(--muted);
    padding: 12px;
  }
  .message {
    flex: 1;
    padding: 24px;
  }
  .message.error {
    color: var(--danger);
    user-select: text;
  }
  .status {
    display: flex;
    justify-content: space-between;
    padding: 4px 8px;
    border-top: 1px solid var(--border);
    font-size: 12px;
  }
  .muted {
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
</style>
