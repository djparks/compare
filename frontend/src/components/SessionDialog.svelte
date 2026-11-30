<script lang="ts">
  // Names a session: "Save Session As" from a comparison, or "Rename" from
  // the session list. The group is optional and suggests existing groups.
  import { onMount, untrack } from "svelte";
  import { api } from "../lib/api";
  import { errorText } from "../lib/state.svelte";

  let {
    title,
    ok,
    name: initialName,
    group: initialGroup = "",
    onsubmit,
    onclose,
  }: {
    title: string;
    ok: string;
    name: string;
    group?: string;
    /** Saves; rejects with a message to show (the dialog stays open). */
    onsubmit: (name: string, group: string) => Promise<void>;
    onclose: () => void;
  } = $props();

  let dialog = $state<HTMLDialogElement>();
  let field = $state<HTMLInputElement>();
  let name = $state(untrack(() => initialName));
  let group = $state(untrack(() => initialGroup));
  let groups = $state<string[]>([]);
  let error = $state("");
  let busy = $state(false);
  const listId = `groups-${Math.random().toString(36).slice(2)}`;

  onMount(() => {
    dialog?.showModal();
    field?.select();
    api
      .sessions()
      .then((list) => (groups = [...new Set(list.map((s) => s.group).filter(Boolean))].sort()))
      .catch(() => {});
  });

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    busy = true;
    error = "";
    try {
      await onsubmit(name.trim(), group.trim());
      dialog?.close();
    } catch (err) {
      error = errorText(err);
    } finally {
      busy = false;
    }
  }
</script>

<dialog bind:this={dialog} onclose={onclose} aria-labelledby="sd-title">
  <form onsubmit={submit}>
    <h2 id="sd-title">{title}</h2>
    <label>
      Name
      <input type="text" bind:this={field} bind:value={name} spellcheck="false" />
    </label>
    <label>
      Group
      <input type="text" bind:value={group} list={listId} placeholder="None" spellcheck="false" />
      <datalist id={listId}>
        {#each groups as g (g)}<option value={g}></option>{/each}
      </datalist>
    </label>
    {#if error}<p class="error" role="alert">{error}</p>{/if}
    <div class="buttons">
      <button type="button" onclick={() => dialog?.close()}>Cancel</button>
      <button type="submit" class="primary" disabled={busy || !name.trim()}>{ok}</button>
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
    width: min(420px, calc(100vw - 32px));
    box-shadow: 0 12px 40px rgba(0, 0, 0, 0.25);
  }
  dialog::backdrop {
    background: rgba(0, 0, 0, 0.3);
  }
  h2 {
    margin: 0 0 12px;
    font-size: 15px;
  }
  form {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }
  label {
    display: grid;
    grid-template-columns: 60px 1fr;
    align-items: center;
    gap: 8px;
  }
  .error {
    color: var(--danger);
    margin: 0;
  }
  .buttons {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
    margin-top: 6px;
  }
</style>
