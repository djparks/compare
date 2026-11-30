<script lang="ts">
  // The line details pane: the current row's left and right lines stacked,
  // with character-level highlights, so a change in a long line is easy to
  // spot.
  import { api } from "../lib/api";
  import { segments } from "../lib/details";

  let {
    left,
    right,
    leftNum,
    rightNum,
    tabWidth,
  }: { left: string | null; right: string | null; leftNum: number; rightNum: number; tabWidth: number } = $props();

  let spans = $state<{ left: [number, number][]; right: [number, number][] }>({ left: [], right: [] });
  let seq = 0;

  $effect(() => {
    const l = left;
    const r = right;
    const my = ++seq;
    if (l === null || r === null || l === r) {
      spans = { left: [], right: [] };
      return;
    }
    const t = setTimeout(async () => {
      try {
        const s = await api.lineDiff(l, r);
        if (my === seq) spans = s;
      } catch {
        // Highlights are a nicety; without the backend there are none.
      }
    }, 60);
    return () => clearTimeout(t);
  });
</script>

<div class="details" style:tab-size={tabWidth} aria-label="Line details">
  {#each [{ text: left, num: leftNum, sp: spans.left, cls: "l" }, { text: right, num: rightNum, sp: spans.right, cls: "r" }] as line, i (i)}
    <div class="line {line.cls}">
      <span class="num">{line.num || ""}</span>
      {#if line.text === null}
        <span class="none">{line.num || (leftNum === 0 && rightNum === 0) ? "" : "(no line)"}</span>
      {:else}
        <code>{#each segments(line.text, line.sp) as seg, j (j)}{#if seg.hl}<mark>{seg.text}</mark>{:else}{seg.text}{/if}{/each}</code>
      {/if}
    </div>
  {/each}
</div>

<style>
  .details {
    border-top: 1px solid var(--border);
    background: var(--bg);
    font-family: var(--code-font);
    font-size: var(--code-size);
    line-height: var(--line-h);
    overflow-x: auto;
    user-select: text;
  }
  .line {
    display: flex;
    min-height: var(--line-h);
    white-space: pre;
    min-width: max-content;
  }
  .num {
    flex: none;
    width: 6ch;
    padding-right: 1ch;
    text-align: right;
    color: var(--muted);
    background: var(--bg-alt);
    border-right: 1px solid var(--border);
    margin-right: 6px;
  }
  .line.l + .line.r {
    border-top: 1px dashed var(--border);
  }
  code {
    font: inherit;
  }
  mark {
    background: var(--intra);
    color: inherit;
    border-radius: 2px;
  }
  .none {
    color: var(--muted);
    font-style: italic;
  }
</style>
