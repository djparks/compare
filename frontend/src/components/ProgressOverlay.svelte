<script lang="ts">
  // Progress for a folder scan or operation, shown over its tab after a
  // short delay (quick operations never flash it).
  import { onMount } from "svelte";
  import type { Busy } from "../lib/foldersession.svelte";

  let { busy, oncancel }: { busy: Busy; oncancel: () => void } = $props();
  let shown = $state(false);

  onMount(() => {
    const t = setTimeout(() => (shown = true), 250);
    return () => clearTimeout(t);
  });

  let p = $derived(busy.progress);
  let phase = $derived(
    !p ? "Starting…" : p.phase === "scan" ? `Reading folders: ${p.done.toLocaleString()} items` : p.phase === "compare" ? `Comparing files: ${p.done.toLocaleString()} of ${p.total.toLocaleString()}` : `${p.done.toLocaleString()} of ${p.total.toLocaleString()} done`,
  );
  let fraction = $derived(p && p.total > 0 ? p.done / p.total : null);
</script>

{#if shown}
  <div class="overlay" role="alertdialog" aria-label={busy.title} aria-busy="true">
    <div class="box">
      <h3>{busy.title}</h3>
      <div class="bar" class:indeterminate={fraction === null}>
        <div style:width={fraction === null ? "30%" : `${Math.round(fraction * 100)}%`}></div>
      </div>
      <p>{phase}</p>
      {#if p?.path}<p class="path" title={p.path}>{p.path}</p>{/if}
      {#if busy.cancellable}
        <div class="buttons"><button onclick={oncancel}>Cancel</button></div>
      {/if}
    </div>
  </div>
{/if}

<style>
  .overlay {
    position: absolute;
    inset: 0;
    z-index: 20;
    display: flex;
    align-items: center;
    justify-content: center;
    background: rgba(0, 0, 0, 0.15);
  }
  .box {
    width: min(420px, calc(100% - 32px));
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: 10px;
    padding: 16px 18px;
    box-shadow: 0 12px 40px rgba(0, 0, 0, 0.25);
  }
  h3 {
    margin: 0 0 10px;
    font-size: 14px;
  }
  .bar {
    height: 6px;
    border-radius: 3px;
    background: var(--bg-alt);
    overflow: hidden;
  }
  .bar div {
    height: 100%;
    background: var(--accent);
    transition: width 0.1s;
  }
  .bar.indeterminate div {
    animation: slide 1.2s ease-in-out infinite;
  }
  @keyframes slide {
    from {
      transform: translateX(-100%);
    }
    to {
      transform: translateX(340%);
    }
  }
  p {
    margin: 8px 0 0;
    color: var(--muted);
    font-variant-numeric: tabular-nums;
  }
  .path {
    font-size: 12px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    direction: rtl;
    text-align: left;
  }
  .buttons {
    display: flex;
    justify-content: flex-end;
    margin-top: 12px;
  }
</style>
