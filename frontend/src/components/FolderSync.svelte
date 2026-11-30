<script lang="ts">
  // A folder sync: choose a direction, preview exactly what will happen,
  // then apply it and read the results.
  import { onDestroy, onMount } from "svelte";
  import { showEnd } from "../lib/actions";
  import { api } from "../lib/api";
  import { dropZone } from "../lib/drop";
  import { describeActions } from "../lib/foldertree";
  import { FolderSession } from "../lib/foldersession.svelte";
  import { formatSize } from "../lib/format";
  import { app, errorText } from "../lib/state.svelte";
  import { tabTitle, type CompareTab } from "../lib/tabs";
  import type { ApplyResult, FolderAction, FolderOptions, FolderPlan, SideName, SyncMode } from "../lib/types";
  import FolderOptionsDialog from "./FolderOptions.svelte";
  import ProgressOverlay from "./ProgressOverlay.svelte";
  import SessionDialog from "./SessionDialog.svelte";

  let { tab }: { tab: CompareTab } = $props();

  const MODES: { mode: SyncMode; label: string; arrow: string; text: string }[] = [
    { mode: "update-right", label: "Update right", arrow: "→", text: "Copy new and newer files from the left to the right. Nothing is deleted." },
    { mode: "update-left", label: "Update left", arrow: "←", text: "Copy new and newer files from the right to the left. Nothing is deleted." },
    { mode: "update-both", label: "Update both", arrow: "↔", text: "Copy new and newer files both ways. Nothing is deleted." },
    { mode: "mirror-right", label: "Mirror to right", arrow: "⇒", text: "Make the right match the left: copy every difference, and delete what's only on the right." },
    { mode: "mirror-left", label: "Mirror to left", arrow: "⇐", text: "Make the left match the right: copy every difference, and delete what's only on the left." },
  ];
  const LIMIT = 1000;
  const SIDES: SideName[] = ["left", "right"];

  const s = new FolderSession("sync");
  const d = app.settings?.sync;
  let mode = $state<SyncMode>(d?.mode ?? "update-right");
  let copyEmptyFolders = $state(d?.copyEmptyFolders ?? false);
  let trash = $state(d?.trash ?? true);
  let preserveTimes = $state(d?.preserveTimes ?? true);
  let preservePerms = $state(d?.preservePerms ?? false);
  let folderOpts = $state<FolderOptions | null>(null);
  let optionsOpen = $state(false);

  let plan = $state<FolderPlan | null>(null);
  /** The mode and options the plan was made with; changing them makes it stale. */
  let planKey = $state("");
  let result = $state<ApplyResult | null>(null);
  let leftPath = $state("");
  let rightPath = $state("");

  let key = $derived(JSON.stringify([mode, copyEmptyFolders, folderOpts, tab.left, tab.right]));
  let stale = $derived(plan !== null && planKey !== key);
  let totals = $derived(plan ? describeActions(plan.actions) : null);
  let modeInfo = $derived(MODES.find((m) => m.mode === mode)!);
  /** The mode the shown preview was made with (the choice may have changed since). */
  let planInfo = $derived(MODES.find((m) => m.mode === (plan?.mode ?? mode))!);

  // Reopen only when the paths change (binding the tab to a session, say,
  // replaces the tab object without changing them).
  let openedPaths = ["", ""];
  $effect(() => {
    const l = tab.left;
    const r = tab.right;
    if (l === openedPaths[0] && r === openedPaths[1]) return;
    openedPaths = [l, r];
    leftPath = l;
    rightPath = r;
    plan = null;
    result = null;
    void openSession(l, r);
  });

  // --- session -------------------------------------------------------------
  let saveSessionOpen = $state(false);
  let restoring = true;

  /** Opens the comparison and restores the session's choices. */
  async function openSession(l: string, r: string) {
    restoring = true;
    if (await s.open(l, r, tab.session ?? "")) {
      const o = s.opened!;
      folderOpts = o.options;
      if (o.sync) {
        mode = o.sync.mode;
        copyEmptyFolders = o.sync.copyEmptyFolders;
        trash = o.sync.trash;
        preserveTimes = o.sync.preserveTimes;
        preservePerms = o.sync.preservePerms;
      }
      app.bind(tab.id, o.session ? { id: o.session.id, name: o.session.name } : null);
    }
    queueMicrotask(() => (restoring = false));
  }

  // The choices are part of the session.
  $effect(() => {
    const ch = { mode, copyEmptyFolders, trash, preserveTimes, preservePerms };
    if (restoring || !s.id) return;
    void api.setSyncChoices(s.id, ch).catch(() => {});
  });

  async function saveSession(name: string, group: string) {
    const x = await api.saveSession("sync", s.id, name, group);
    app.bind(tab.id, { id: x.id, name: x.name });
    app.toast(`Saved the session “${x.name}”.`, "info");
  }

  onMount(() => {
    const offs = SIDES.map((name) =>
      dropZone(`sync-${name}-${tab.id}`, (paths) => {
        if (paths.length !== 1) return app.toast("Drop one folder on a side.");
        setPaths(name === "left" ? paths[0]! : tab.left, name === "right" ? paths[0]! : tab.right);
      }),
    );
    return () => offs.forEach((f) => f());
  });
  onDestroy(() => s.close());

  function setPaths(l: string, r: string) {
    if (l !== tab.left || r !== tab.right) app.update(tab.id, l, r);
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

  async function preview() {
    result = null;
    if (!(await s.open(tab.left, tab.right, tab.session ?? ""))) return;
    const m = mode;
    const empty = copyEmptyFolders;
    const v = await s.scan(folderOpts ? ($state.snapshot(folderOpts) as FolderOptions) : null);
    if (!v) return;
    if (!folderOpts) folderOpts = v.options;
    const p = await s.run("Planning the sync", () => api.folderPlan(s.id, { op: "sync", mode: m, sync: { copyEmptyFolders: empty } }), false);
    if (!p) return;
    plan = p;
    // What the plan was made with; changing any of it while previewing makes it stale.
    planKey = JSON.stringify([m, empty, folderOpts, tab.left, tab.right]);
  }

  async function apply() {
    if (!plan || !totals || plan.actions.length === 0) return;
    const parts = [];
    if (totals.copies) parts.push(`copy ${totals.copies.toLocaleString()} files (${formatSize(totals.bytes)})`);
    if (totals.folders) parts.push(`create ${totals.folders.toLocaleString()} folders`);
    if (totals.deletes) parts.push(`delete ${totals.deletes.toLocaleString()} items${trash ? " (to the trash)" : " permanently"}`);
    let msg = `This will ${parts.join(", ")}.`;
    if (totals.overwrites) msg += `\n${totals.overwrites.toLocaleString()} existing files will be replaced.`;
    const ok = totals.deletes ? `Delete and Sync` : "Sync";
    const choice = await app.ask({
      title: planInfo.label,
      message: msg,
      buttons: ["Cancel", ok],
      primary: totals.deletes ? undefined : ok,
      danger: totals.deletes ? ok : undefined,
    });
    if (choice !== ok) return;
    const res = await s.apply($state.snapshot(plan.actions) as FolderAction[], { trash, preserveTimes, preservePerms }, `Sync (${planInfo.label.toLowerCase()})`, true);
    if (res) {
      result = res;
      plan = null;
    }
  }

  async function saveDefaults() {
    if (!app.settings) return;
    try {
      app.settings = await api.saveSettings({
        ...$state.snapshot(app.settings),
        sync: { mode, copyEmptyFolders, trash, preserveTimes, preservePerms },
      });
      app.toast("Saved as the defaults for new syncs.", "info");
    } catch (e) {
      app.toast(errorText(e));
    }
  }

  function kindLabel(a: FolderAction): string {
    switch (a.kind) {
      case "copy":
        return a.overwrite ? "Replace" : "Copy";
      case "delete":
        return "Delete";
      case "rmdir":
        return "Remove folder";
      case "mkdir":
        return "New folder";
    }
  }

  function arrow(a: FolderAction): string {
    if (a.kind === "copy" || a.kind === "mkdir") return a.side === "right" ? "→" : "←";
    return a.side === "right" ? "✕ right" : "✕ left";
  }
</script>

<div class="sync">
  <div class="paths">
    {#each SIDES as which (which)}
      <div class="side" data-drop={`sync-${which}-${tab.id}`}>
        {#if which === "left"}
          <input type="text" bind:value={leftPath} use:showEnd={leftPath} spellcheck="false" aria-label="Left folder"
            onkeydown={(e) => e.key === "Enter" && commit("left")} onblur={() => commit("left")} />
        {:else}
          <input type="text" bind:value={rightPath} use:showEnd={rightPath} spellcheck="false" aria-label="Right folder"
            onkeydown={(e) => e.key === "Enter" && commit("right")} onblur={() => commit("right")} />
        {/if}
        <button onclick={() => browse(which)}>Folder…</button>
      </div>
    {/each}
  </div>

  <div class="body">
    <section class="setup" aria-label="Sync settings">
      <div class="modes" role="radiogroup" aria-label="Sync mode">
        {#each MODES as m (m.mode)}
          <label class="mode" class:on={mode === m.mode} class:danger={m.mode.startsWith("mirror")}>
            <input type="radio" bind:group={mode} value={m.mode} />
            <span class="arrow">{m.arrow}</span>
            <span><strong>{m.label}</strong><br /><span class="muted">{m.text}</span></span>
          </label>
        {/each}
      </div>
      <div class="opts">
        <label><input type="checkbox" bind:checked={copyEmptyFolders} /> Copy empty folders</label>
        <label><input type="checkbox" bind:checked={trash} /> Move deleted items to the trash</label>
        <label><input type="checkbox" bind:checked={preserveTimes} /> Keep modification times</label>
        <label><input type="checkbox" bind:checked={preservePerms} /> Keep permissions</label>
      </div>
      <div class="actions">
        <button onclick={() => (optionsOpen = true)} title="Compare method, times, filters, links">Compare Options…</button>
        <button onclick={saveDefaults}>Save as Defaults</button>
        <button onclick={() => (saveSessionOpen = true)} disabled={!s.id}
          title="Save these folders and choices as a named session">{tab.title ? "Save Session As…" : "Save Session…"}</button>
        <button onclick={() => app.open({ kind: "folder", left: tab.left, right: tab.right })}>Open as Folder Comparison</button>
        <span class="grow"></span>
        <button class="primary" onclick={preview} disabled={!!s.busy}>{plan && !stale ? "Preview Again" : "Preview"}</button>
      </div>
    </section>

    {#if s.error}
      <div class="message error" role="alert">{s.error}</div>
    {:else if result}
      {@const r = result.summary}
      <section class="result" aria-label="Results">
        <h3>{r.errors ? `Finished with ${r.errors} ${r.errors === 1 ? "error" : "errors"}` : "Sync finished"}</h3>
        <p>
          Copied {r.copied.toLocaleString()} files ({formatSize(r.bytes)}), deleted {r.deleted.toLocaleString()}, created
          {r.created.toLocaleString()} folders{r.skipped ? `, skipped ${r.skipped}` : ""}.
        </p>
        {#if result.log}<p class="muted">The log is in <span class="path">{result.log}</span></p>{/if}
        {#if r.errors || r.skipped}
          <ul class="issues">
            {#each result.outcomes.filter((o) => o.err || o.note).slice(0, LIMIT) as o, i (i)}
              <li class:err={!!o.err}><span class="path">{o.action.rel}</span> — {o.err ?? o.note}</li>
            {/each}
          </ul>
        {/if}
      </section>
    {:else if plan && totals}
      <section class="plan" aria-label="Preview">
        <header>
          <h3>Preview: {planInfo.label}</h3>
          <span class="muted">
            {#if plan.actions.length === 0}
              Nothing to do — the folders are in sync for this mode.
            {:else}
              {totals.copies.toLocaleString()} to copy ({formatSize(totals.bytes)}){totals.overwrites ? `, ${totals.overwrites} replacing` : ""}
              {#if totals.folders}· {totals.folders} new folders{/if}
              {#if totals.deletes}· <span class="del">{totals.deletes} to delete</span>{/if}
              {#if plan.skipped.length}· {plan.skipped.length} skipped{/if}
            {/if}
          </span>
          <span class="grow"></span>
          {#if stale}<span class="stale">The settings changed: preview again.</span>{/if}
          <button class:primary={!totals.deletes} class:danger={!!totals.deletes} onclick={apply}
            disabled={stale || plan.actions.length === 0 || !!s.busy}>Apply…</button>
        </header>
        {#if plan.actions.length}
          <table>
            <thead><tr><th>Action</th><th></th><th>Path</th><th class="num">Size</th><th>Why</th></tr></thead>
            <tbody>
              {#each plan.actions.slice(0, LIMIT) as a, i (i)}
                <tr class="k-{a.kind}" class:over={a.overwrite}>
                  <td>{kindLabel(a)}</td>
                  <td class="arrow">{arrow(a)}</td>
                  <td class="path" title={a.dst}>{a.rel}{a.dir ? "/" : ""}</td>
                  <td class="num">{a.kind === "copy" ? formatSize(a.size) : ""}</td>
                  <td class="muted">{a.reason ?? ""}</td>
                </tr>
              {/each}
            </tbody>
          </table>
          {#if plan.actions.length > LIMIT}<p class="muted">…and {(plan.actions.length - LIMIT).toLocaleString()} more.</p>{/if}
        {/if}
        {#if plan.skipped.length}
          <details>
            <summary>{plan.skipped.length} skipped</summary>
            <ul class="issues">
              {#each plan.skipped.slice(0, LIMIT) as k (k.key)}
                <li><span class="path">{k.path}</span> — {k.reason}</li>
              {/each}
            </ul>
          </details>
        {/if}
      </section>
    {:else}
      <p class="message">Choose how to sync, then <strong>Preview</strong> to see every change before anything is copied or deleted.</p>
    {/if}
  </div>

  {#if s.busy}
    <ProgressOverlay busy={s.busy} oncancel={() => s.cancel()} />
  {/if}
</div>

{#if saveSessionOpen}
  <SessionDialog title="Save Session As" ok="Save" name={tab.title ?? tabTitle(tab)} onsubmit={saveSession} onclose={() => (saveSessionOpen = false)} />
{/if}
{#if optionsOpen}
  <FolderOptionsDialog options={folderOpts ?? app.settings!.folder} onapply={(o) => (folderOpts = o)} onclose={() => (optionsOpen = false)} />
{/if}

<style>
  .sync {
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
  .body {
    flex: 1;
    min-height: 0;
    overflow: auto;
    padding: 12px;
    display: flex;
    flex-direction: column;
    gap: 12px;
  }
  section {
    border: 1px solid var(--border);
    border-radius: 8px;
    padding: 10px 12px;
  }
  .modes {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(220px, 1fr));
    gap: 6px;
  }
  .mode {
    display: flex;
    gap: 8px;
    align-items: flex-start;
    padding: 6px 8px;
    border: 1px solid var(--border);
    border-radius: 6px;
    cursor: pointer;
    font-size: 12px;
  }
  .mode strong {
    font-size: 13px;
  }
  .mode.on {
    border-color: var(--accent);
    background: color-mix(in srgb, var(--accent) 10%, transparent);
  }
  .mode.on.danger {
    border-color: var(--danger);
    background: color-mix(in srgb, var(--danger) 8%, transparent);
  }
  .mode input {
    margin-top: 2px;
  }
  .mode .arrow {
    font-size: 18px;
    line-height: 1;
    width: 20px;
    text-align: center;
  }
  .opts {
    display: flex;
    flex-wrap: wrap;
    gap: 6px 18px;
    margin: 10px 0;
  }
  .opts label {
    display: flex;
    gap: 6px;
    align-items: center;
  }
  .actions,
  .plan header {
    display: flex;
    gap: 8px;
    align-items: center;
    flex-wrap: wrap;
  }
  .grow {
    flex: 1;
  }
  h3 {
    margin: 0;
    font-size: 14px;
  }
  .plan header {
    margin-bottom: 8px;
  }
  table {
    width: 100%;
    border-collapse: collapse;
    font-size: 12px;
  }
  th {
    text-align: left;
    color: var(--muted);
    font-weight: 600;
    border-bottom: 1px solid var(--border);
    padding: 2px 6px;
  }
  td {
    padding: 2px 6px;
    border-bottom: 1px solid color-mix(in srgb, var(--border) 50%, transparent);
    white-space: nowrap;
  }
  td.path {
    white-space: normal;
    word-break: break-all;
    user-select: text;
  }
  .num {
    text-align: right;
    font-variant-numeric: tabular-nums;
  }
  .arrow {
    text-align: center;
    color: var(--muted);
  }
  tr.k-delete td:first-child,
  tr.k-rmdir td:first-child,
  .del {
    color: var(--danger);
    font-weight: 600;
  }
  tr.over td:first-child {
    color: var(--iso);
  }
  button.danger {
    background: var(--danger);
    border-color: var(--danger);
    color: #fff;
  }
  .stale {
    color: var(--iso);
    font-weight: 600;
  }
  .issues {
    margin: 6px 0 0;
    padding-left: 18px;
    font-size: 12px;
  }
  .issues li.err {
    color: var(--danger);
  }
  .path {
    user-select: text;
    word-break: break-all;
  }
  .muted {
    color: var(--muted);
  }
  .message {
    color: var(--muted);
    margin: 0;
  }
  .message.error {
    color: var(--danger);
  }
  details summary {
    cursor: pointer;
    margin-top: 8px;
    color: var(--muted);
  }
  p {
    margin: 4px 0;
  }
</style>
