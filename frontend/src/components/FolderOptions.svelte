<script lang="ts">
  // Options for one folder comparison: compare method, times, filters,
  // links, name matching and flatten. "Save as Defaults" also stores them
  // for new comparisons.
  import { onMount, untrack } from "svelte";
  import { api } from "../lib/api";
  import { app, errorText } from "../lib/state.svelte";
  import type { FolderOptions } from "../lib/types";

  let { options, onapply, onclose }: { options: FolderOptions; onapply: (o: FolderOptions) => void; onclose: () => void } =
    $props();

  let dialog = $state<HTMLDialogElement>();
  // Edit a copy taken when the dialog opens; Cancel discards it.
  let draft = $state<FolderOptions>(untrack(() => structuredClone($state.snapshot(options)) as FolderOptions));
  let include = $state(draft.include.join(", "));
  let exclude = $state(draft.exclude.join(", "));

  onMount(() => dialog?.showModal());

  function split(s: string): string[] {
    return s
      .split(/[,;\n]/)
      .map((p) => p.trim())
      .filter(Boolean);
  }

  function result(): FolderOptions {
    const o = $state.snapshot(draft) as FolderOptions;
    o.include = split(include);
    o.exclude = split(exclude);
    o.timeTolerance = Math.max(0, Math.min(86400, Math.round(+o.timeTolerance || 0)));
    return o;
  }

  function apply(e: SubmitEvent) {
    e.preventDefault();
    onapply(result());
    dialog?.close();
  }

  async function saveDefaults() {
    if (!app.settings) return;
    try {
      const o = result();
      app.settings = await api.saveSettings({ ...$state.snapshot(app.settings), folder: { ...o, align: [] } });
      app.toast("Saved as the defaults for new folder comparisons.", "info");
    } catch (err) {
      app.toast(errorText(err));
    }
  }
</script>

<dialog bind:this={dialog} onclose={onclose} aria-labelledby="fo-title">
  <form onsubmit={apply}>
    <h2 id="fo-title">Folder comparison options</h2>

    <fieldset>
      <legend>Compare files by</legend>
      <label class="radio"><input type="radio" bind:group={draft.method} value="quick" /> Size and modification time (quick)</label>
      <label class="radio"><input type="radio" bind:group={draft.method} value="content" /> Content, byte by byte</label>
      <label class="radio">
        <input type="radio" bind:group={draft.method} value="rules" /> Content, with the text compare options
        <span class="hint">Files that differ only in ignored ways (see Settings) show as unimportant.</span>
      </label>
    </fieldset>

    <fieldset>
      <legend>Modification times</legend>
      <label>
        Equal within
        <input type="number" min="0" max="86400" bind:value={draft.timeTolerance} class="num" /> seconds
      </label>
      <label class="check">
        <input type="checkbox" bind:checked={draft.ignoreHourOffsets} />
        Ignore differences of whole hours (daylight saving, time zones)
      </label>
    </fieldset>

    <fieldset>
      <legend>Filters</legend>
      <label class="wide">
        Include files
        <input type="text" bind:value={include} placeholder="everything (e.g. *.go, docs/*.md)" />
      </label>
      <label class="wide">
        Exclude
        <input type="text" bind:value={exclude} placeholder="nothing (e.g. node_modules, .git, *.tmp)" />
      </label>
      <span class="hint">Comma-separated. A name pattern matches at any depth; one with a / matches from the top. ** matches any folders.</span>
      <label class="check"><input type="checkbox" bind:checked={draft.gitignore} /> Also hide what .gitignore files ignore</label>
    </fieldset>

    <fieldset>
      <legend>Structure</legend>
      <label>
        Symbolic links
        <select bind:value={draft.symlinks}>
          <option value="follow">Follow (compare what they point to)</option>
          <option value="target">Compare the link targets</option>
          <option value="skip">Skip</option>
        </select>
      </label>
      <label>
        Match names ignoring case
        <select bind:value={draft.caseNames}>
          <option value="auto">When the file system ignores case</option>
          <option value="on">Always</option>
          <option value="off">Never</option>
        </select>
      </label>
      <label class="check">
        <input type="checkbox" bind:checked={draft.flatten} /> Flatten folders (pair files by name, wherever they are)
      </label>
    </fieldset>

    <div class="buttons">
      <button type="button" class="left" onclick={saveDefaults}>Save as Defaults</button>
      <button type="button" onclick={() => dialog?.close()}>Cancel</button>
      <button type="submit" class="primary">Compare</button>
    </div>
  </form>
</dialog>

<style>
  dialog {
    border: 1px solid var(--border);
    border-radius: 10px;
    background: var(--bg);
    color: var(--fg);
    padding: 20px;
    width: min(560px, calc(100vw - 32px));
    max-height: calc(100vh - 40px);
    box-shadow: 0 12px 40px rgba(0, 0, 0, 0.25);
  }
  dialog::backdrop {
    background: rgba(0, 0, 0, 0.3);
  }
  h2 {
    margin: 0 0 12px;
    font-size: 15px;
  }
  fieldset {
    border: 1px solid var(--border);
    border-radius: 8px;
    margin: 0 0 12px;
    padding: 8px 12px 10px;
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  legend {
    font-weight: 600;
    padding: 0 4px;
  }
  label {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  label.radio {
    flex-wrap: wrap;
  }
  label.wide input {
    flex: 1;
  }
  .hint {
    color: var(--muted);
    font-size: 12px;
    flex-basis: 100%;
    padding-left: 22px;
  }
  fieldset > .hint {
    padding-left: 0;
  }
  .num {
    width: 72px;
    background: var(--bg);
    border: 1px solid var(--border);
    border-radius: 6px;
    padding: 3px 6px;
  }
  .buttons {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
  }
  .buttons .left {
    margin-right: auto;
  }
</style>
