<script lang="ts">
  // Replacements for one comparison: text on the left that counts as equal
  // to other text on the right (a renamed identifier, a changed prefix).
  // Rows they make equal show as unimportant differences.
  import { onMount, untrack } from "svelte";
  import type { Replacement } from "../lib/types";

  let {
    list,
    prefill,
    onapply,
    onclose,
  }: {
    list: Replacement[];
    /** Text for a new replacement (from the current difference). */
    prefill: { left: string; right: string } | null;
    onapply: (list: Replacement[]) => Promise<boolean>;
    onclose: () => void;
  } = $props();

  let dialog = $state<HTMLDialogElement>();
  let rows = $state<Replacement[]>(
    untrack(() => {
      const r = list.map((x) => ({ ...x }));
      if (prefill && !r.some((x) => x.left === prefill.left && x.right === prefill.right)) {
        r.push({ left: prefill.left, right: prefill.right, regex: false });
      }
      if (r.length === 0) r.push({ left: "", right: "", regex: false });
      return r;
    }),
  );
  let busy = $state(false);

  onMount(() => {
    dialog?.showModal();
    const inputs = dialog?.querySelectorAll<HTMLInputElement>("input[type=text]");
    inputs?.[inputs.length - 2]?.focus();
  });

  async function apply(e: SubmitEvent) {
    e.preventDefault();
    busy = true;
    const clean = rows.filter((r) => r.left !== "" || r.right !== "").map((r) => ({ ...r }));
    // Errors (an empty side, a bad expression) are shown by the caller;
    // keep the dialog open so they can be fixed.
    const ok = await onapply(clean);
    busy = false;
    if (ok) dialog?.close();
  }
</script>

<dialog bind:this={dialog} onclose={onclose} aria-labelledby="rep-title">
  <form onsubmit={apply}>
    <h2 id="rep-title">Replacements</h2>
    <p class="hint">
      Text matching <em>Left</em> on the left side counts as equal to text matching <em>Right</em> on the right side, for
      this pair of files. Lines that only differ this way become unimportant differences.
    </p>
    <div class="grid">
      <span class="head">Left</span><span class="head">Right</span><span class="head">Regex</span><span></span>
      {#each rows as r, i (i)}
        <input type="text" bind:value={r.left} spellcheck="false" aria-label="Left text {i + 1}" />
        <input type="text" bind:value={r.right} spellcheck="false" aria-label="Right text {i + 1}" />
        <input type="checkbox" bind:checked={r.regex} aria-label="Regular expression {i + 1}" />
        <button type="button" class="icon" title="Remove" aria-label="Remove replacement {i + 1}"
          onclick={() => (rows = rows.filter((_, j) => j !== i))}>×</button>
      {/each}
    </div>
    <button type="button" class="add" onclick={() => rows.push({ left: "", right: "", regex: false })}>+ Add</button>
    <div class="buttons">
      <button type="button" onclick={() => dialog?.close()}>Cancel</button>
      <button type="submit" class="primary" disabled={busy}>Apply</button>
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
    width: min(620px, calc(100vw - 32px));
    box-shadow: 0 12px 40px rgba(0, 0, 0, 0.25);
  }
  dialog::backdrop {
    background: rgba(0, 0, 0, 0.3);
  }
  h2 {
    margin: 0 0 6px;
    font-size: 15px;
  }
  .hint {
    color: var(--muted);
    margin: 0 0 12px;
    line-height: 1.4;
  }
  .grid {
    display: grid;
    grid-template-columns: 1fr 1fr auto auto;
    gap: 6px 8px;
    align-items: center;
    max-height: 50vh;
    overflow: auto;
  }
  .head {
    font-size: 12px;
    color: var(--muted);
  }
  .grid input[type="text"] {
    min-width: 0;
    font-family: var(--code-font);
  }
  .add {
    margin-top: 8px;
  }
  .buttons {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
    margin-top: 16px;
  }
</style>
