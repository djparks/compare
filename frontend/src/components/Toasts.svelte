<script lang="ts">
  import { app } from "../lib/state.svelte";
</script>

<div class="toasts" aria-live="polite">
  {#each app.toasts as t (t.id)}
    <div class="toast" class:error={t.kind === "error"} role={t.kind === "error" ? "alert" : "status"}>
      <span>{t.text}</span>
      <button class="icon" aria-label="Dismiss" onclick={() => app.dismiss(t.id)}>×</button>
    </div>
  {/each}
</div>

<style>
  .toasts {
    position: fixed;
    right: 16px;
    bottom: 40px;
    display: flex;
    flex-direction: column;
    gap: 8px;
    max-width: min(480px, calc(100vw - 32px));
    z-index: 20;
  }
  .toast {
    display: flex;
    gap: 8px;
    align-items: start;
    background: var(--bg-alt);
    border: 1px solid var(--border);
    border-left: 4px solid var(--accent);
    border-radius: 8px;
    padding: 10px 8px 10px 12px;
    box-shadow: 0 4px 16px rgba(0, 0, 0, 0.18);
    white-space: pre-line;
    user-select: text;
  }
  .toast.error {
    border-left-color: var(--danger);
  }
  .toast span {
    flex: 1;
  }
</style>
