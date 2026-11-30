<script lang="ts">
  // A modal question (save before closing, discard edits, …). The native
  // window.confirm isn't available in every web view, and a native dialog
  // from Go would block the window while testing in a browser.
  import { onMount } from "svelte";
  import type { Question } from "../lib/state.svelte";

  let { q }: { q: Question } = $props();
  let dialog = $state<HTMLDialogElement>();
  let chosen: string | null = null;

  onMount(() => {
    dialog?.showModal();
    dialog?.querySelector<HTMLButtonElement>("button.primary")?.focus();
  });

  function choose(b: string) {
    chosen = b;
    dialog?.close();
  }
</script>

<dialog bind:this={dialog} onclose={() => q.resolve(chosen)} aria-labelledby="q-title" aria-describedby="q-msg">
  <h2 id="q-title">{q.title}</h2>
  <p id="q-msg">{q.message}</p>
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
    width: min(440px, calc(100vw - 32px));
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
  .buttons {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
  }
  .danger {
    color: var(--danger);
  }
</style>
