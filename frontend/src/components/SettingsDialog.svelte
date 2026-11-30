<script lang="ts">
  import { onMount } from "svelte";
  import { api } from "../lib/api";
  import { applyAppearance } from "../lib/appearance";
  import { app, errorText } from "../lib/state.svelte";
  import type { CompareOptions, Settings } from "../lib/types";
  import FileTypesEditor from "./FileTypesEditor.svelte";
  import KeymapEditor from "./KeymapEditor.svelte";

  let dialog = $state<HTMLDialogElement>();
  // Edit a copy; Cancel discards it.
  let draft = $state<Settings>(structuredClone($state.snapshot(app.settings!)) as Settings);
  let saving = $state(false);
  // Edited as text: one pattern per line.
  let ignoreText = $state(draft.ignorePatterns.join("\n"));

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
      const next = $state.snapshot(draft) as Settings;
      next.ignorePatterns = ignoreText.split("\n").map((l) => l.trim()).filter(Boolean);
      next.converters = next.converters.filter((c) => c.command.trim() !== "");
      const saved = await api.saveSettings(next);
      app.settings = saved;
      applyAppearance(saved);
      // Open comparisons re-diff (keeping edits) when a compare option
      // changed; look settings apply live.
      const key = (s: Settings) =>
        JSON.stringify([s.compare, s.algorithm, s.intraline, s.fallbackEncoding, s.fileTypes, s.ignorePatterns, s.detectMoves, s.converters]);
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
      <label class="check"><input type="checkbox" bind:checked={draft.syntax} /> Syntax highlighting</label>
      <label>
        Difference colours
        <select bind:value={draft.palette}>
          <option value="default">Red and green</option>
          <option value="colorblind">Colour-blind safe (blue and orange)</option>
        </select>
      </label>
      <label>
        Interface font
        <input type="text" bind:value={draft.uiFontFamily} placeholder="System font" spellcheck="false" />
      </label>
      <label>
        Interface font size
        <input type="number" min="0" max="24" bind:value={draft.uiFontSize} title="0 uses the default (13)" />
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

    <fieldset>
      <legend>Smart compare</legend>
      <label class="check"><input type="checkbox" bind:checked={draft.detectMoves} /> Mark blocks of lines that moved</label>
      <label class="stack">
        Ignore text matching these regular expressions (one per line), such as timestamps or IDs
        <textarea bind:value={ignoreText} rows="3" spellcheck="false" placeholder={"\\d{4}-\\d{2}-\\d{2}T[\\d:.]+Z\nid=\\w+"}></textarea>
      </label>
    </fieldset>

    <fieldset>
      <legend>File types</legend>
      <p class="hint">
        Rules by file name: the first type whose patterns match applies. Files that match none use the options above
        (“Everything Else”). A comparison can pick another type from its info bar.
      </p>
      <FileTypesEditor bind:types={draft.fileTypes} defaults={() => api.defaultFileTypes()} />
    </fieldset>

    <fieldset>
      <legend>Converters</legend>
      <p class="hint">
        Turn files into text before comparing them, for example <code>pdftotext -layout {"{file}"} -</code> for
        *.pdf. The command's output is compared; {"{file}"} is the file's path. Converted sides are read-only.
      </p>
      {#each draft.converters as c, i (i)}
        <div class="conv">
          <input type="text" bind:value={c.name} placeholder="Name" aria-label="Converter name" />
          <input type="text" value={c.patterns.join(", ")} placeholder="*.pdf" spellcheck="false" aria-label="{c.name} file patterns"
            onchange={(e) => (c.patterns = (e.currentTarget as HTMLInputElement).value.split(/[,;]/).map((p) => p.trim()).filter(Boolean))} />
          <input type="text" bind:value={c.command} placeholder="command {'{file}'}" spellcheck="false" aria-label="{c.name} command" />
          <button type="button" class="icon" aria-label="Remove {c.name}" onclick={() => (draft.converters = draft.converters.filter((_, j) => j !== i))}>×</button>
        </div>
      {/each}
      <div><button type="button" onclick={() => draft.converters.push({ name: "", patterns: [], command: "" })}>+ Add Converter</button></div>
    </fieldset>

    <fieldset>
      <legend>Keyboard</legend>
      <KeymapEditor bind:keymap={draft.keymap} />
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
    width: min(720px, calc(100vw - 32px));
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
  label.stack {
    display: flex;
    flex-direction: column;
    align-items: stretch;
    gap: 4px;
  }
  textarea {
    font-family: var(--code-font);
    font-size: 12px;
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: 6px;
    padding: 4px 8px;
    resize: vertical;
    user-select: text;
  }
  .hint {
    margin: 0;
    color: var(--muted);
    font-size: 12px;
    line-height: 1.4;
  }
  .conv {
    display: grid;
    grid-template-columns: 120px 140px 1fr auto;
    gap: 6px;
  }
  .conv input {
    min-width: 0;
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
