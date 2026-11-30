<script lang="ts">
  // A modal question (save before closing, discard edits, …). The native
  // window.confirm isn't available in every web view, and a native dialog
  // from Go would block the window while testing in a browser.
  import { onMount, untrack } from "svelte";
  import type { Question } from "../lib/state.svelte";

  let { q }: { q: Question } = $props();
  let dialog = $state<HTMLDialogElement>();
  let chosen: string | null = null;
  let value = $state(untrack(() => q.input ?? "")); // each question mounts a new dialog ({#key})
  let field = $state<HTMLInputElement>();

  onMount(() => {
    dialog?.showModal();
    if (field) {
      field.focus();
      // Select the name without its extension, as Finder does.
      const dot = value.lastIndexOf(".");
      field.setSelectionRange(0, dot > 0 ? dot : value.length);
    } else dialog?.querySelector<HTMLButtonElement>("button.primary")?.focus();
  });

  function choose(b: string) {
    chosen = b;
    dialog?.close();
  }
</script>

<dialog bind:this={dialog} onclose={() => q.resolve(chosen, value)} aria-labelledby="q-title" aria-describedby="q-msg">
  <h2 id="q-title">{q.title}</h2>
  <p id="q-msg">{q.message}</p>
  {#if q.input !== undefined}
    <input type="text" bind:this={field} bind:value aria-label={q.title}
      onkeydown={(e) => {
        if (e.key === "Enter" && q.primary) {
          e.preventDefault();
          choose(q.primary);
        }
      }} />
  {/if}
  {#if q.detail}<pre class="detail">{q.detail}</pre>{/if}
  <div class="buttons">
    {#each q.buttons as b (b)}
      <button class:primary={b === q.primary} class:danger={b === q.danger} onclick={() => choose(b)}>{b}</button>
    {/each}
  </div>
</dialog>

<style>
  dialog {
    border: 1px solid var(--border);
    border-radius: 10px;
    background: var(--bg);
    color: var(--fg);
    padding: 20px;
    width: min(480px, calc(100vw - 32px));
    box-shadow: 0 12px 40px rgba(0, 0, 0, 0.25);
  }
  dialog::backdrop {
    background: rgba(0, 0, 0, 0.3);
  }
  h2 {
    margin: 0 0 8px;
    font-size: 15px;
  }
  p {
    margin: 0 0 18px;
    color: var(--muted);
    line-height: 1.45;
    white-space: pre-line;
  }
  input {
    width: 100%;
    margin: -8px 0 18px;
  }
  .detail {
    max-height: 200px;
    overflow: auto;
    margin: -8px 0 18px;
    padding: 8px;
    background: var(--bg-alt);
    border: 1px solid var(--border);
    border-radius: 6px;
    font-size: 12px;
    white-space: pre-wrap;
    user-select: text;
  }
  .buttons {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
  }
  .danger {
    color: var(--danger);
  }
</style>
