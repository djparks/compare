<script lang="ts">
  // The keyboard shortcuts in effect (preset plus your changes), as a
  // cheat sheet. Settings › Keyboard changes them.
  import { onMount } from "svelte";
  import { COMMANDS, display, FIXED_KEYS } from "../lib/keymap";
  import { app } from "../lib/state.svelte";

  let { onclose }: { onclose: () => void } = $props();
  let dialog = $state<HTMLDialogElement>();
  const mac = navigator.platform.toLowerCase().includes("mac");
  const groups = [...new Set(COMMANDS.map((c) => c.group))];

  onMount(() => dialog?.showModal());
</script>

<dialog bind:this={dialog} onclose={onclose} aria-labelledby="sc-title">
  <h2 id="sc-title">Keyboard shortcuts</h2>
  <div class="cols">
    {#each groups as g (g)}
      <section>
        <h3>{g}</h3>
        <dl>
          {#each COMMANDS.filter((c) => c.group === g) as c (c.id)}
            {@const keys = app.keymap.bound.get(c.id) ?? []}
            <dt>{c.label}</dt>
            <dd>{keys.length ? keys.map((k) => display(k, mac)).join(" · ") : "—"}</dd>
          {/each}
        </dl>
      </section>
    {/each}
    <section>
      <h3>Other keys</h3>
      <dl>
        {#each FIXED_KEYS as f (f.keys)}
          <dt>{f.what}</dt>
          <dd>{f.keys}</dd>
        {/each}
      </dl>
    </section>
  </div>
  <div class="buttons">
    <button onclick={() => { dialog?.close(); app.settingsOpen = true; }}>Change Shortcuts…</button>
    <button class="primary" onclick={() => dialog?.close()}>Close</button>
  </div>
</dialog>

<style>
  dialog {
    border: 1px solid var(--border);
    border-radius: 10px;
    background: var(--bg);
    color: var(--fg);
    padding: 20px;
    width: min(860px, calc(100vw - 32px));
    max-height: calc(100vh - 48px);
    box-shadow: 0 12px 40px rgba(0, 0, 0, 0.25);
  }
  dialog::backdrop {
    background: rgba(0, 0, 0, 0.3);
  }
  h2 {
    margin: 0 0 10px;
    font-size: 16px;
  }
  .cols {
    columns: 2 360px;
    column-gap: 28px;
  }
  section {
    break-inside: avoid;
    margin-bottom: 12px;
  }
  h3 {
    margin: 0 0 4px;
    font-size: 12px;
    color: var(--muted);
    text-transform: uppercase;
    letter-spacing: 0.04em;
  }
  dl {
    display: grid;
    grid-template-columns: 1fr auto;
    gap: 2px 12px;
    margin: 0;
  }
  dt {
    font-size: 13px;
  }
  dd {
    margin: 0;
    font-size: 12px;
    color: var(--muted);
    text-align: right;
    font-variant-numeric: tabular-nums;
  }
  .buttons {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
    margin-top: 8px;
  }
</style>
