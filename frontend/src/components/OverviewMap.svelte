<script lang="ts">
  // The thumbnail strip at the right edge: where the differences are in the
  // whole comparison, and which part is on screen. Click or drag to jump.
  import { onMount } from "svelte";
  import { overviewRuns } from "../lib/overview";
  import type { Hunk, Row } from "../lib/types";

  let {
    rows,
    counted,
    minor,
    viewport,
    onjump,
  }: {
    rows: Row[];
    counted: Hunk[];
    minor: boolean;
    /** Visible rows as fractions [top, bottom] of all rows. */
    viewport: [number, number];
    onjump: (fraction: number) => void;
  } = $props();

  let canvas = $state<HTMLCanvasElement>();
  let box = $state<HTMLDivElement>();
  let height = $state(0);
  let dragging = false;

  function draw() {
    const c = canvas;
    if (!c || !box) return;
    const dpr = window.devicePixelRatio || 1;
    const w = box.clientWidth;
    const h = box.clientHeight;
    height = h;
    c.width = Math.max(1, Math.round(w * dpr));
    c.height = Math.max(1, Math.round(h * dpr));
    const ctx = c.getContext("2d");
    if (!ctx) return;
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.clearRect(0, 0, w, h);
    const css = getComputedStyle(box);
    const colors: Record<string, string> = {
      changed: css.getPropertyValue("--ov-changed").trim(),
      left: css.getPropertyValue("--ov-left").trim(),
      right: css.getPropertyValue("--ov-right").trim(),
      minor: css.getPropertyValue("--ov-minor").trim(),
      moved: css.getPropertyValue("--ov-moved").trim(),
    };
    for (const run of overviewRuns(rows, counted, minor, h)) {
      ctx.fillStyle = colors[run.kind] ?? "red";
      ctx.fillRect(1, run.y, w - 2, run.h);
    }
  }

  $effect(() => {
    void rows;
    void counted;
    void minor;
    draw();
  });

  onMount(() => {
    const ro = new ResizeObserver(() => draw());
    if (box) ro.observe(box);
    const mq = window.matchMedia("(prefers-color-scheme: dark)");
    const theme = new MutationObserver(() => draw());
    theme.observe(document.documentElement, { attributes: true, attributeFilter: ["data-theme", "data-palette"] });
    mq.addEventListener("change", draw);
    return () => {
      ro.disconnect();
      theme.disconnect();
      mq.removeEventListener("change", draw);
    };
  });

  function jump(e: PointerEvent) {
    if (!box) return;
    const r = box.getBoundingClientRect();
    onjump(Math.min(1, Math.max(0, (e.clientY - r.top) / r.height)));
  }
</script>

<div
  class="overview"
  bind:this={box}
  role="presentation"
  title="Overview of differences: click or drag to jump"
  onpointerdown={(e) => {
    dragging = true;
    (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
    jump(e);
  }}
  onpointermove={(e) => dragging && jump(e)}
  onpointerup={() => (dragging = false)}
>
  <canvas bind:this={canvas}></canvas>
  {#if rows.length > 0}
    <div
      class="view"
      style:top="{viewport[0] * height}px"
      style:height="{Math.max(4, (viewport[1] - viewport[0]) * height)}px"
    ></div>
  {/if}
</div>

<style>
  .overview {
    position: relative;
    width: 16px;
    background: var(--bg-alt);
    border-left: 1px solid var(--border);
    cursor: pointer;
    touch-action: none;
  }
  canvas {
    position: absolute;
    inset: 0;
    width: 100%;
    height: 100%;
  }
  .view {
    position: absolute;
    left: 0;
    right: 0;
    border: 1px solid var(--muted);
    background: rgba(127, 127, 127, 0.18);
    border-radius: 2px;
    pointer-events: none;
  }
</style>
