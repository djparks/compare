<script lang="ts">
  import { EditorState } from "@codemirror/state";
  import { EditorView, lineNumbers } from "@codemirror/view";
  import { onMount } from "svelte";
  import { showEnd } from "../lib/actions";
  import { buildDecorations, lineHeightFor, type Side } from "../lib/align";
  import { api } from "../lib/api";
  import { dropZone } from "../lib/drop";
  import { formatSize } from "../lib/format";
  import { setScroll, syncScroll } from "../lib/scrollsync";
  import { app, errorText } from "../lib/state.svelte";
  import type { CompareTab } from "../lib/tabs";
  import type { FileInfo, TextView } from "../lib/types";

  let { tab, active }: { tab: CompareTab; active: boolean } = $props();

  // Raw (not deeply reactive): a big file's rows would be slow to proxy.
  let view = $state.raw<TextView | null>(null);
  let error = $state("");
  let loading = $state(false);
  let current = $state(-1); // index into important hunks
  let leftEl = $state<HTMLDivElement>();
  let rightEl = $state<HTMLDivElement>();
  let leftPath = $state("");
  let rightPath = $state("");
  let editors: EditorView[] = [];

  // Navigation skips hunks made only of ignored differences.
  let hunks = $derived(view ? view.hunks.filter((h) => h[2] === 0) : []);
  let minorCount = $derived(view ? view.hunks.length - hunks.length : 0);
  let binary = $derived(view !== null && (view.left.binary || view.right.binary));

  // Reload when the paths or the settings change.
  $effect(() => {
    const { left, right } = tab;
    void app.settingsRev;
    leftPath = left;
    rightPath = right;
    void load(left, right);
  });

  async function load(left: string, right: string) {
    loading = true;
    try {
      view = await api.compareText(left, right);
      error = "";
      current = -1;
    } catch (e) {
      view = null;
      error = errorText(e);
    } finally {
      loading = false;
    }
  }

  // (Re)build the panes when the view, the elements or the font change.
  $effect(() => {
    const v = view;
    const fontSize = app.settings?.fontSize ?? 13;
    const tabWidth = app.settings?.tabWidth ?? 4;
    if (!v || binary || !leftEl || !rightEl) return;
    const lineH = lineHeightFor(fontSize);
    const make = (parent: HTMLElement, lines: string[], side: Side) => {
      const doc = lines.join("\n");
      const decorations = buildDecorations(EditorState.create({ doc }).doc, lines.length, v.rows, v.spans, side, lineH);
      return new EditorView({
        parent,
        state: EditorState.create({
          doc,
          extensions: [
            lineNumbers(),
            EditorState.readOnly.of(true), // editing arrives in Phase 3
            EditorState.tabSize.of(tabWidth),
            EditorView.decorations.of(decorations),
          ],
        }),
      });
    };
    const l = make(leftEl, v.leftLines, 1);
    const r = make(rightEl, v.rightLines, 2);
    editors = [l, r];
    const unsync = syncScroll(l.scrollDOM, r.scrollDOM);
    return () => {
      unsync();
      l.destroy();
      r.destroy();
      editors = [];
    };
  });

  function goTo(delta: number) {
    if (hunks.length === 0 || editors.length === 0) return;
    current = Math.max(0, Math.min(hunks.length - 1, current + delta));
    const row = hunks[current]![0];
    const lineH = lineHeightFor(app.settings?.fontSize ?? 13);
    const top = Math.max(0, row * lineH - editors[0]!.scrollDOM.clientHeight / 3);
    // Row i is at the same y in both panes, so set both directly.
    for (const e of editors) setScroll(e.scrollDOM, top, e.scrollDOM.scrollLeft);
  }

  function setPaths(left: string, right: string) {
    if (left === tab.left && right === tab.right) void load(left, right);
    else app.update(tab.id, left, right);
  }

  function commit(side: "left" | "right") {
    const l = leftPath.trim();
    const r = rightPath.trim();
    if (side === "left" ? l !== tab.left : r !== tab.right) setPaths(l, r);
  }

  async function browse(side: "left" | "right") {
    try {
      const start = side === "left" ? tab.left : tab.right;
      const p = await api.browseFile(`Choose the ${side} file`, start);
      if (p) setPaths(side === "left" ? p : tab.left, side === "right" ? p : tab.right);
    } catch (e) {
      app.toast(errorText(e));
    }
  }

  onMount(() => {
    const zone = (side: "left" | "right") => (paths: string[]) => {
      if (paths.length === 2) setPaths(paths[0]!, paths[1]!);
      else if (paths.length === 1) setPaths(side === "left" ? paths[0]! : tab.left, side === "right" ? paths[0]! : tab.right);
      else app.toast(`Drop one or two files, not ${paths.length}.`);
    };
    const offL = dropZone(`left-${tab.id}`, zone("left"));
    const offR = dropZone(`right-${tab.id}`, zone("right"));
    return () => {
      offL();
      offR();
    };
  });

  function onKeydown(e: KeyboardEvent) {
    if (!active || app.settingsOpen) return;
    const mod = e.metaKey || e.ctrlKey;
    if (e.key === "F8" || (e.altKey && e.key === "ArrowDown")) {
      e.preventDefault();
      goTo(+1);
    } else if (e.key === "F7" || (e.altKey && e.key === "ArrowUp")) {
      e.preventDefault();
      goTo(-1);
    } else if (e.key === "F5" || (mod && e.key.toLowerCase() === "r")) {
      e.preventDefault(); // otherwise the web view reloads the whole app
      void load(tab.left, tab.right);
    }
  }

  function info(f: FileInfo): string {
    if (f.binary) return `Binary · ${formatSize(f.size)}`;
    const parts = [
      f.encoding + (f.bom ? " BOM" : ""),
      f.lineEnding === "none" ? "no line endings" : f.lineEnding + (f.mixedLineEndings ? " (mixed)" : ""),
      `${f.lines.toLocaleString()} lines`,
      formatSize(f.size),
      new Date(f.modTime).toLocaleString(),
    ];
    return parts.join(" · ");
  }

  let status = $derived.by(() => {
    if (!view) return "";
    if (binary) return view.identical ? "Binary files are identical" : "Binary files differ";
    if (view.identical) return minorCount > 0 ? "Identical, apart from ignored differences" : "Files are identical";
    const n = hunks.length;
    const pos = current >= 0 ? `Difference ${current + 1} of ${n}` : `${n} difference${n === 1 ? "" : "s"}`;
    return minorCount > 0 ? `${pos} (+${minorCount} ignored)` : pos;
  });
</script>

<svelte:window onkeydown={onKeydown} />

<div class="compare">
  <div class="paths">
    {#each ["left", "right"] as const as side (side)}
      <div class="side">
        <div class="pathbar">
          {#if side === "left"}
            <input type="text" bind:value={leftPath} use:showEnd={leftPath} spellcheck="false" aria-label="Left file"
              onkeydown={(e) => e.key === "Enter" && commit("left")} onblur={() => commit("left")} />
          {:else}
            <input type="text" bind:value={rightPath} use:showEnd={rightPath} spellcheck="false" aria-label="Right file"
              onkeydown={(e) => e.key === "Enter" && commit("right")} onblur={() => commit("right")} />
          {/if}
          <button onclick={() => browse(side)}>Browse…</button>
        </div>
        <div class="info">{view ? info(side === "left" ? view.left : view.right) : " "}</div>
      </div>
    {/each}
  </div>

  <div class="toolbar">
    <button onclick={() => goTo(-1)} disabled={hunks.length === 0} title="Previous difference (F7)">↑ Prev</button>
    <button onclick={() => goTo(+1)} disabled={hunks.length === 0} title="Next difference (F8)">↓ Next</button>
    <button onclick={() => setPaths(tab.right, tab.left)} title="Swap sides">⇄ Swap</button>
    <button onclick={() => load(tab.left, tab.right)} title="Reload both files (F5)">⟳ Reload</button>
    {#if loading}<span class="muted">Comparing…</span>{/if}
  </div>

  {#if error}
    <div class="message error" role="alert">{error}</div>
  {:else if binary}
    <div class="message">{status}. A binary (hex) view arrives in Phase 7.</div>
  {/if}
  <div class="panes" hidden={!!error || binary}>
    <div class="pane" data-drop={`left-${tab.id}`} bind:this={leftEl}></div>
    <div class="pane" data-drop={`right-${tab.id}`} bind:this={rightEl}></div>
  </div>

  <footer class="status">
    <span>{status}</span>
    {#if view && !binary}<span class="muted">{view.algorithm} · {view.diffMillis.toFixed(1)} ms</span>{/if}
  </footer>
</div>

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
  .info {
    margin-top: 4px;
    color: var(--muted);
    font-size: 12px;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .toolbar {
    display: flex;
    gap: 6px;
    align-items: center;
    padding: 6px 8px;
    border-bottom: 1px solid var(--border);
  }
  .muted {
    color: var(--muted);
  }
  .panes {
    flex: 1;
    min-height: 0;
    display: grid;
    grid-template-columns: 1fr 1fr;
  }
  .panes[hidden] {
    display: none;
  }
  .pane {
    min-width: 0;
    min-height: 0;
  }
  .pane + .pane {
    border-left: 1px solid var(--border);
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
    padding: 4px 8px;
    border-top: 1px solid var(--border);
    color: var(--fg);
    font-size: 12px;
    font-variant-numeric: tabular-nums;
  }
</style>
