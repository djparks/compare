<script lang="ts">
  import { onMount } from "svelte";
  import { api } from "../lib/api";
  import { dropZone } from "../lib/drop";
  import { dirName, relativeTime, shortenPath } from "../lib/format";
  import { baseName } from "../lib/tabs";
  import { app, errorText } from "../lib/state.svelte";
  import type { Kind, Recent } from "../lib/types";
  import PathPicker from "./PathPicker.svelte";

  let { onopen }: { onopen: (left: string, right: string, kind?: Kind) => Promise<void> } = $props();

  let recent = $state<Recent[]>([]);
  // Paths used before, newest first, for the inputs' suggestions.
  let history = $derived([...new Set(recent.flatMap((r) => [r.left, r.right]))]);

  async function refresh() {
    try {
      recent = await api.recent();
    } catch {
      recent = [];
    }
  }

  onMount(() => {
    void refresh();
    return dropZone("home", (paths) => {
      if (paths.length === 2) {
        [app.homeLeft, app.homeRight] = [paths[0]!, paths[1]!];
        void compare();
      } else if (paths.length === 1) {
        if (!app.homeLeft || app.homeRight) app.homeLeft = paths[0]!;
        else app.homeRight = paths[0]!;
      } else app.toast(`Drop one or two items, not ${paths.length}.`);
    });
  });

  // Coming back to Home refreshes the list (a comparison may have been added).
  $effect(() => {
    if (app.tabs.active === 0) void refresh();
  });

  async function compare() {
    await onopen(app.homeLeft.trim(), app.homeRight.trim());
  }

  async function sync() {
    await onopen(app.homeLeft.trim(), app.homeRight.trim(), "sync");
  }

  function swap() {
    [app.homeLeft, app.homeRight] = [app.homeRight, app.homeLeft];
  }

  async function remove(r: Recent) {
    try {
      await api.removeRecent(r);
      await refresh();
    } catch (e) {
      app.toast(errorText(e));
    }
  }

  async function clearAll() {
    try {
      await api.clearRecent();
      await refresh();
    } catch (e) {
      app.toast(errorText(e));
    }
  }
</script>

<div class="home">
  <section class="new" data-drop="home" aria-label="New comparison">
    <h1>New comparison</h1>
    <p class="hint">Choose two files or two folders, or drop them here.</p>
    <PathPicker label="Left" bind:value={app.homeLeft} {history} onenter={compare} />
    <div class="middle">
      <button class="icon" title="Swap left and right" aria-label="Swap left and right" onclick={swap}>⇅</button>
    </div>
    <PathPicker label="Right" bind:value={app.homeRight} {history} onenter={compare} />
    <div class="actions">
      <button disabled={!app.homeLeft.trim() || !app.homeRight.trim()} onclick={sync} title="Sync two folders: preview, then copy and delete">Sync Folders…</button>
      <button class="primary" disabled={!app.homeLeft.trim() || !app.homeRight.trim()} onclick={compare}>Compare</button>
    </div>
  </section>

  <section class="recent" aria-label="Recent comparisons">
    <header>
      <h2>Recent</h2>
      {#if recent.length > 0}<button class="icon" onclick={clearAll}>Clear all</button>{/if}
    </header>
    {#if recent.length === 0}
      <p class="hint">Comparisons you open appear here.</p>
    {:else}
      <ul>
        {#each recent as r (r.kind + r.left + r.right)}
          {@const ld = dirName(r.left)}
          {@const rd = dirName(r.right)}
          <li>
            <button class="entry" title={`${r.left}\n${r.right}`} onclick={() => onopen(r.left, r.right, r.kind)}>
              <span class="kind">{r.kind === "sync" ? "🔄" : r.kind === "folder" ? "📁" : "📄"}</span>
              <span class="paths">
                <span class="names">{baseName(r.left)} ↔ {baseName(r.right)}</span>
                <span class="dirs">{ld === rd ? shortenPath(ld) : `${shortenPath(ld, 36)}  ↔  ${shortenPath(rd, 36)}`}</span>
              </span>
              <span class="when">{relativeTime(r.when)}</span>
            </button>
            <button class="icon remove" aria-label="Remove from recent" title="Remove" onclick={() => remove(r)}>×</button>
          </li>
        {/each}
      </ul>
    {/if}
  </section>
  {#if app.version}<footer>gocompare {app.version}</footer>{/if}
</div>

<style>
  .home {
    flex: 1;
    overflow-y: auto;
    padding: 28px 24px;
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 24px;
  }
  section {
    width: min(760px, 100%);
  }
  .new {
    background: var(--bg-alt);
    border: 1px solid var(--border);
    border-radius: 10px;
    padding: 18px 20px;
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  h1,
  h2 {
    margin: 0;
    font-size: 16px;
  }
  .hint {
    margin: 0 0 6px;
    color: var(--muted);
  }
  .middle {
    display: flex;
    justify-content: center;
  }
  .actions {
    display: flex;
    gap: 8px;
    justify-content: flex-end;
    margin-top: 8px;
  }
  .recent header {
    display: flex;
    justify-content: space-between;
    align-items: center;
    margin-bottom: 8px;
  }
  ul {
    list-style: none;
    margin: 0;
    padding: 0;
    border: 1px solid var(--border);
    border-radius: 8px;
    overflow: hidden;
  }
  li {
    display: flex;
    align-items: center;
    border-bottom: 1px solid var(--border);
  }
  li:last-child {
    border-bottom: none;
  }
  .entry {
    flex: 1;
    min-width: 0;
    display: flex;
    gap: 10px;
    align-items: center;
    text-align: left;
    border: none;
    border-radius: 0;
    background: transparent;
    padding: 8px 10px;
  }
  .entry:hover {
    background: var(--bg-hover);
  }
  .paths {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
  }
  .paths span {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .names {
    font-weight: 600;
  }
  .dirs {
    color: var(--muted);
    font-size: 12px;
  }
  .when {
    color: var(--muted);
    font-size: 12px;
    white-space: nowrap;
  }
  .remove {
    color: var(--muted);
    margin-right: 6px;
  }
  footer {
    color: var(--muted);
    font-size: 12px;
  }
</style>
