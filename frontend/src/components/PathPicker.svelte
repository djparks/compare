<script lang="ts">
  import { showEnd } from "../lib/actions";
  import { api } from "../lib/api";
  import { app, errorText } from "../lib/state.svelte";

  let {
    label,
    value = $bindable(""),
    history = [],
    onenter,
  }: { label: string; value?: string; history?: string[]; onenter?: () => void } = $props();

  const listId = `history-${Math.random().toString(36).slice(2)}`;

  async function browse(folder: boolean) {
    try {
      const title = `Choose the ${label.toLowerCase()} ${folder ? "folder" : "file"}`;
      const p = folder ? await api.browseFolder(title, value) : await api.browseFile(title, value);
      if (p) value = p;
    } catch (e) {
      app.toast(errorText(e));
    }
  }
</script>

<div class="picker">
  <label>
    <span>{label}</span>
    <input
      type="text"
      bind:value
      use:showEnd={value}
      list={listId}
      placeholder="Path to a file or folder"
      spellcheck="false"
      autocomplete="off"
      onkeydown={(e) => e.key === "Enter" && onenter?.()}
    />
  </label>
  <datalist id={listId}>
    {#each history as h (h)}<option value={h}></option>{/each}
  </datalist>
  <button onclick={() => browse(false)} title="Choose a file">File…</button>
  <button onclick={() => browse(true)} title="Choose a folder">Folder…</button>
</div>

<style>
  .picker {
    display: flex;
    gap: 6px;
    align-items: end;
  }
  label {
    flex: 1;
    display: flex;
    flex-direction: column;
    gap: 4px;
    min-width: 0;
  }
  label span {
    color: var(--muted);
    font-size: 12px;
  }
  input {
    width: 100%;
  }
</style>
