<script lang="ts">
  // Side-by-side hex view for binary files: 16 bytes per row, offset, hex
  // and printable characters, with differing bytes highlighted. Bytes are
  // compared at the same offset. Rows are virtualized.
  import { api } from "../lib/api";
  import { errorText } from "../lib/state.svelte";
  import { formatSize } from "../lib/format";
  import { hexByte, hexOffset, printable, rangeIndexAt } from "../lib/hex";
  import type { BinaryView } from "../lib/types";

  let { left, right, active }: { left: string; right: string; active: boolean } = $props();

  const ROW_H = 20;
  const PER_ROW = 16;

  let view = $state<BinaryView | null>(null);
  let data = $state.raw<[Uint8Array, Uint8Array]>([new Uint8Array(), new Uint8Array()]);
  let error = $state("");
  let scroller = $state<HTMLDivElement>();
  let scrollTop = $state(0);
  let height = $state(400);
  let current = $state(-1); // index into view.ranges

  let rowCount = $derived(Math.ceil(Math.max(data[0].length, data[1].length) / PER_ROW));
  let first = $derived(Math.max(0, Math.floor(scrollTop / ROW_H) - 5));
  let last = $derived(Math.min(rowCount, Math.ceil((scrollTop + height) / ROW_H) + 5));

  $effect(() => {
    void load(left, right);
  });

  function decode(b64: string): Uint8Array {
    const bin = atob(b64 ?? "");
    const out = new Uint8Array(bin.length);
    for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i);
    return out;
  }

  async function load(l: string, r: string) {
    try {
      const v = await api.binaryCompare(l, r);
      data = [decode(v.leftData), decode(v.rightData)];
      view = v;
      error = "";
      current = -1;
    } catch (e) {
      error = errorText(e);
      view = null;
    }
  }

  /** Bytes differ at offset (one side may be past its end). */
  function differs(off: number): boolean {
    const [a, b] = data;
    return off >= a.length || off >= b.length ? a.length !== b.length : a[off] !== b[off];
  }

  function goTo(i: number) {
    if (!view || view.ranges.length === 0) return;
    current = Math.max(0, Math.min(view.ranges.length - 1, i));
    const row = Math.floor(view.ranges[current]![0] / PER_ROW);
    if (scroller) scroller.scrollTop = Math.max(0, row * ROW_H - scroller.clientHeight / 3);
  }

  function step(delta: number) {
    if (!view || !view.ranges.length) return;
    if (current < 0) {
      // From the first row on screen.
      const off = Math.floor(scrollTop / ROW_H) * PER_ROW;
      const i = rangeIndexAt(view.ranges, off);
      goTo(delta > 0 ? i : i - 1);
    } else goTo(current + delta);
  }

  function onKey(e: KeyboardEvent) {
    if (!active) return;
    if (e.key === "F8") {
      e.preventDefault();
      step(1);
    } else if (e.key === "F7") {
      e.preventDefault();
      step(-1);
    }
  }
</script>

<svelte:window onkeydown={onKey} />

<div class="hex">
  {#if error}
    <div class="message error" role="alert">{error}</div>
  {:else if view}
    <div class="bar">
      <button onclick={() => step(-1)} disabled={!view.ranges.length} title="Previous difference (F7)">↑ Prev</button>
      <button onclick={() => step(1)} disabled={!view.ranges.length} title="Next difference (F8)">↓ Next</button>
      <span>
        {#if view.identical}
          Binary files are identical ({formatSize(view.left.size)})
        {:else}
          {view.diffBytes.toLocaleString()} {view.diffBytes === 1 ? "byte differs" : "bytes differ"}
          {#if view.left.size !== view.right.size}· sizes {formatSize(view.left.size)} and {formatSize(view.right.size)}{/if}
          {#if current >= 0}· difference {current + 1} of {view.ranges.length.toLocaleString()}{/if}
        {/if}
      </span>
      {#if view.truncated}<span class="muted">Showing the first 16 MB of each file.</span>{/if}
      <span class="muted grow">Compared byte for byte at the same offsets.</span>
    </div>
    <div class="scroller" bind:this={scroller} bind:clientHeight={height} onscroll={() => (scrollTop = scroller?.scrollTop ?? 0)}>
      <div class="spacer" style:height="{rowCount * ROW_H}px">
        {#each { length: last - first } as _, k (first + k)}
          {@const row = first + k}
          {@const base = row * PER_ROW}
          <div class="row" style:top="{row * ROW_H}px">
            <span class="off">{hexOffset(base)}</span>
            {#each data as bytes, side (side)}
              <span class="side" class:right={side === 1}>
                <span class="bytes">
                  {#each { length: PER_ROW } as _, i (i)}
                    {@const off = base + i}
                    {#if off < bytes.length}<span class:d={differs(off)}>{hexByte(bytes[off]!)}</span>{:else}<span>{"\u00a0\u00a0"}</span>{/if}
                  {/each}
                </span>
                <span class="chars">
                  {#each { length: PER_ROW } as _, i (i)}
                    {@const off = base + i}
                    {#if off < bytes.length}<span class:d={differs(off)}>{printable(bytes[off]!)}</span>{:else}<span>{"\u00a0"}</span>{/if}
                  {/each}
                </span>
              </span>
            {/each}
          </div>
        {/each}
      </div>
    </div>
  {:else}
    <div class="message">Loading…</div>
  {/if}
</div>

<style>
  .hex {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
  }
  .bar {
    display: flex;
    gap: 10px;
    align-items: center;
    padding: 6px 8px;
    border-bottom: 1px solid var(--border);
    font-variant-numeric: tabular-nums;
    flex-wrap: wrap;
  }
  .grow {
    flex: 1;
    text-align: right;
  }
  .muted {
    color: var(--muted);
  }
  .scroller {
    flex: 1;
    min-height: 0;
    overflow: auto;
    font-family: var(--code-font);
    font-size: 12px;
    user-select: text;
  }
  .spacer {
    position: relative;
    min-width: max-content;
  }
  .row {
    position: absolute;
    left: 0;
    height: 20px;
    line-height: 20px;
    white-space: pre;
    display: flex;
    gap: 16px;
    padding: 0 8px;
  }
  .off {
    color: var(--muted);
  }
  .side {
    display: flex;
    gap: 10px;
  }
  .side.right {
    border-left: 1px solid var(--border);
    padding-left: 16px;
  }
  .bytes span + span {
    margin-left: 0.6ch;
  }
  .chars {
    color: var(--muted);
  }
  .d {
    background: var(--intra);
    color: var(--fg);
    border-radius: 2px;
  }
  .message {
    padding: 24px;
    color: var(--muted);
  }
  .message.error {
    color: var(--danger);
  }
</style>
