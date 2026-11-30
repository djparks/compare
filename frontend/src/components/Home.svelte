<script lang="ts">
  import { onMount } from "svelte";
  import { api } from "../lib/api";
  import { dropZone } from "../lib/drop";
  import { dirName, relativeTime, shortenPath } from "../lib/format";
  import { baseName } from "../lib/tabs";
  import { app, errorText } from "../lib/state.svelte";
  import type { Kind, Recent, SessionInfo } from "../lib/types";
  import PathPicker from "./PathPicker.svelte";
  import SessionDialog from "./SessionDialog.svelte";

  let { onopen }: { onopen: (left: string, right: string, kind?: Kind) => Promise<void> } = $props();

  let recent = $state<Recent[]>([]);
  let sessions = $state<SessionInfo[]>([]);
  let sessionsError = $state("");
  let renaming = $state<SessionInfo | null>(null);
  // Sessions by group ("" first), each sorted by name (the backend sorts).
  let grouped = $derived.by(() => {
    const m = new Map<string, SessionInfo[]>();
    for (const x of sessions) m.set(x.group, [...(m.get(x.group) ?? []), x]);
    return [...m.entries()];
  });
  // Paths used before, newest first, for the inputs' suggestions.
  let history = $derived([...new Set(recent.flatMap((r) => [r.left, r.right]))]);

  async function refresh() {
    try {
      recent = await api.recent();
    } catch {
      recent = [];
    }
    try {
      sessions = await api.sessions();
      sessionsError = "";
    } catch (e) {
      sessions = [];
      sessionsError = errorText(e);
    }
  }

  async function openSession(x: SessionInfo) {
    try {
      app.open(await api.openSession(x.id));
    } catch (e) {
      app.toast(errorText(e));
      await refresh();
    }
  }

  async function rename(name: string, group: string) {
    const x = await api.renameSession(renaming!.id, name, group);
    // Open tabs of this session show the new name.
    for (const t of app.tabs.list) if (t.kind !== "home" && t.session === x.id) app.bind(t.id, { id: x.id, name: x.name });
    await refresh();
  }

  async function removeSession(x: SessionInfo) {
    const c = await app.ask({
      title: "Delete session?",
      message: `Delete the session “${x.name}”? Its alignments, rules and options are forgotten; the files and folders aren't touched.`,
      buttons: ["Cancel", "Delete"],
      primary: "Cancel",
      danger: "Delete",
    });
    if (c !== "Delete") return;
    try {
      await api.deleteSession(x.id);
      for (const t of app.tabs.list) if (t.kind !== "home" && t.session === x.id) app.bind(t.id, null);
      await refresh();
    } catch (e) {
      app.toast(errorText(e));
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

  {#if sessions.length > 0 || sessionsError}
    <section class="recent" aria-label="Saved sessions">
      <header><h2>Sessions</h2></header>
      {#if sessionsError}<p class="hint error">{sessionsError}</p>{/if}
      {#each grouped as [group, list] (group)}
        {#if group}<h3 class="group">{group}</h3>{/if}
        <ul>
          {#each list as x (x.id)}
            <li>
              <button class="entry" title={`${x.left}\n${x.right}`} onclick={() => openSession(x)}>
                <span class="kind">{x.kind === "sync" ? "🔄" : x.kind === "folder" ? "📁" : x.kind === "table" ? "▦" : "📄"}</span>
                <span class="paths">
                  <span class="names">{x.name}</span>
                  <span class="dirs">{baseName(x.left)} ↔ {baseName(x.right)}</span>
                </span>
                <span class="when">{relativeTime(x.modified)}</span>
              </button>
              <button class="icon remove" aria-label="Rename {x.name}" title="Rename or move to a group" onclick={() => (renaming = x)}>✎</button>
              <button class="icon remove" aria-label="Delete {x.name}" title="Delete" onclick={() => removeSession(x)}>×</button>
            </li>
          {/each}
        </ul>
      {/each}
    </section>
  {/if}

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
              <span class="kind">{r.kind === "sync" ? "🔄" : r.kind === "folder" ? "📁" : r.kind === "table" ? "▦" : "📄"}</span>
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

{#if renaming}
  <SessionDialog title="Rename Session" ok="Rename" name={renaming.name} group={renaming.group} onsubmit={rename} onclose={() => (renaming = null)} />
{/if}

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
  .group {
    font-size: 12px;
    font-weight: 600;
    color: var(--muted);
    margin: 10px 0 4px;
  }
  .error {
    color: var(--danger);
  }
  .recent ul + .group {
    margin-top: 12px;
  }
  footer {
    color: var(--muted);
    font-size: 12px;
  }
</style>
