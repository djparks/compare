<script lang="ts">
  import { onMount } from "svelte";
  import { api } from "../lib/api";
  import { applyAppearance } from "../lib/appearance";
  import { app, errorText } from "../lib/state.svelte";
  import type { CompareOptions, Settings } from "../lib/types";

  let dialog = $state<HTMLDialogElement>();
  // Edit a copy; Cancel discards it.
  let draft = $state<Settings>(structuredClone($state.snapshot(app.settings!)) as Settings);
  let saving = $state(false);

  const ignoreOptions: [keyof CompareOptions, string][] = [
    ["ignoreCase", "Case differences"],
    ["ignoreSpaceChange", "Changes in the amount of whitespace"],
    ["ignoreAllSpace", "All whitespace"],
    ["ignoreLeadingSpace", "Whitespace at line start"],
    ["ignoreTrailingSpace", "Whitespace at line end"],
    ["ignoreBlankLines", "Added or removed blank lines"],
    ["ignoreLineEndings", "Line endings (LF / CRLF / CR) and a missing final newline"],
  ];

  onMount(() => dialog?.showModal());

  function close() {
    app.settingsOpen = false;
  }

  async function save(e: SubmitEvent) {
    e.preventDefault();
    saving = true;
    try {
      const before = app.settings!;
      const saved = await api.saveSettings($state.snapshot(draft) as Settings);
      app.settings = saved;
      applyAppearance(saved);
      // Open comparisons re-diff (keeping edits) when a compare option
      // changed; look settings apply live.
      const key = (s: Settings) => JSON.stringify([s.compare, s.algorithm, s.intraline, s.fallbackEncoding]);
      if (key(before) !== key(saved)) app.settingsRev++;
      close();
    } catch (err) {
      app.toast(errorText(err));
    } finally {
      saving = false;
    }
  }
</script>

<dialog bind:this={dialog} onclose={close} aria-labelledby="settings-title">
  <form onsubmit={save}>
    <h2 id="settings-title">Settings</h2>

    <fieldset>
      <legend>Appearance</legend>
      <label>
        Theme
        <select bind:value={draft.theme}>
          <option value="system">Match system</option>
          <option value="light">Light</option>
          <option value="dark">Dark</option>
        </select>
      </label>
      <label>
        Code font
        <input type="text" bind:value={draft.fontFamily} placeholder="System monospace" spellcheck="false" />
      </label>
      <label>
        Font size
        <input type="number" min="6" max="72" bind:value={draft.fontSize} />
      </label>
      <label>
        Tab width
        <input type="number" min="1" max="16" bind:value={draft.tabWidth} />
      </label>
    </fieldset>

    <fieldset>
      <legend>Ignore when comparing</legend>
      {#each ignoreOptions as [key, label] (key)}
        <label class="check"><input type="checkbox" bind:checked={draft.compare[key]} /> {label}</label>
      {/each}
    </fieldset>

    <fieldset>
      <legend>Comparison</legend>
      <label>
        Line matching
        <select bind:value={draft.algorithm}>
          <option value="histogram">Histogram (readable; fast on big files)</option>
          <option value="myers">Myers (minimal, like diff)</option>
        </select>
      </label>
      <label>
        Highlight inside lines
        <select bind:value={draft.intraline}>
          <option value="word">By word</option>
          <option value="char">By character</option>
          <option value="none">Off</option>
        </select>
      </label>
      <label>
        Encoding for non-Unicode files
        <select bind:value={draft.fallbackEncoding}>
          <option value="Windows-1252">Windows-1252</option>
          <option value="ISO-8859-1">ISO-8859-1 (Latin-1)</option>
        </select>
      </label>
    </fieldset>

    <div class="buttons">
      <button type="button" onclick={() => dialog?.close()}>Cancel</button>
      <button type="submit" class="primary" disabled={saving}>Save</button>
    </div>
  </form>
</dialog>

<style>
  dialog {
    border: 1px solid var(--border);
    border-radius: 12px;
    background: var(--bg);
    color: var(--fg);
    padding: 0;
    width: min(560px, calc(100vw - 32px));
    max-height: calc(100vh - 48px);
  }
  dialog::backdrop {
    background: rgba(0, 0, 0, 0.35);
  }
  form {
    padding: 18px 20px;
    display: flex;
    flex-direction: column;
    gap: 12px;
  }
  h2 {
    margin: 0;
    font-size: 16px;
  }
  fieldset {
    border: 1px solid var(--border);
    border-radius: 8px;
    padding: 10px 12px;
    display: grid;
    gap: 8px;
  }
  legend {
    color: var(--muted);
    padding: 0 4px;
  }
  label {
    display: grid;
    grid-template-columns: 180px 1fr;
    align-items: center;
    gap: 8px;
  }
  label.check {
    display: flex;
  }
  input[type="number"] {
    width: 80px;
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: 6px;
    padding: 4px 8px;
  }
  .buttons {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
  }
</style>
