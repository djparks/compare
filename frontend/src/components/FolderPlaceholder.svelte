<script lang="ts">
  import type { CompareTab } from "../lib/tabs";

  let { tab }: { tab: CompareTab } = $props();
</script>

<div class="placeholder">
  <h2>Folder comparison</h2>
  <dl>
    <dt>Left</dt>
    <dd>{tab.left}</dd>
    <dt>Right</dt>
    <dd>{tab.right}</dd>
  </dl>
  <p>The folder view arrives in Phase 5. This comparison is saved in Recent, so you can reopen it from Home.</p>
</div>

<style>
  .placeholder {
    padding: 32px;
    color: var(--muted);
    max-width: 760px;
  }
  h2 {
    color: var(--fg);
    margin-top: 0;
    font-size: 16px;
  }
  dl {
    display: grid;
    grid-template-columns: auto 1fr;
    gap: 4px 12px;
  }
  dt {
    font-weight: 600;
  }
  dd {
    margin: 0;
    user-select: text;
    word-break: break-all;
  }
</style>
