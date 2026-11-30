<script lang="ts">
  import { app } from "../lib/state.svelte";
  import { tabTitle } from "../lib/tabs";

  function onAux(e: MouseEvent, id: number) {
    if (e.button === 1) void app.requestClose(id); // middle-click closes
  }
</script>

<nav class="tabbar" aria-label="Comparisons">
  <div class="tabs" role="tablist">
    {#each app.tabs.list as tab (tab.id)}
      {@const active = tab.id === app.tabs.active}
      <div class="tab" class:active role="presentation" onauxclick={(e) => onAux(e, tab.id)}>
        <button
          class="label"
          role="tab"
          aria-selected={active}
          title={tab.kind === "home" ? "Home" : `${tab.left}\n${tab.right}`}
          onclick={() => app.activate(tab.id)}
        >
          {#if tab.kind === "home"}⌂ {:else if tab.kind === "folder"}📁 {:else if tab.kind === "table"}▦ {/if}{tabTitle(tab)}{#if app.dirty[tab.id]}<span class="dot" title="Unsaved changes"> ●</span>{/if}
        </button>
        {#if tab.kind !== "home"}
          <button class="close icon" aria-label="Close {tabTitle(tab)}" onclick={() => app.requestClose(tab.id)}>×</button>
        {/if}
      </div>
    {/each}
  </div>
  <button class="icon settings" title="Keyboard shortcuts ({app.keymap.label('help.shortcuts')})" aria-label="Keyboard shortcuts" onclick={() => (app.shortcutsOpen = true)}>?</button>
  <button class="icon settings" title="Settings ({app.keymap.label('settings')})" aria-label="Settings" onclick={() => (app.settingsOpen = true)}>⚙</button>
</nav>

<style>
  .tabbar {
    display: flex;
    align-items: stretch;
    background: var(--bg-alt);
    border-bottom: 1px solid var(--border);
    min-height: 34px;
  }
  .tabs {
    display: flex;
    flex: 1;
    min-width: 0;
    overflow-x: auto;
  }
  .tab {
    display: flex;
    align-items: center;
    border-right: 1px solid var(--border);
    max-width: 260px;
    min-width: 0;
  }
  .tab.active {
    background: var(--bg);
    box-shadow: inset 0 -2px 0 var(--accent);
  }
  .label {
    border: none;
    background: transparent;
    border-radius: 0;
    padding: 6px 4px 6px 12px;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
    min-width: 0;
  }
  .tab:not(:has(.close)) .label {
    padding-right: 12px;
  }
  .label:hover {
    background: transparent;
  }
  .dot {
    color: var(--accent);
  }
  .close {
    margin-right: 4px;
    color: var(--muted);
  }
  .settings {
    font-size: 16px;
    margin: 0 6px;
  }
</style>
