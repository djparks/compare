<script lang="ts">
  import { onMount } from "svelte";
  import { api, hasBackend, onFileDrop } from "./lib/api";
  import { applyAppearance } from "./lib/appearance";
  import { dispatchDrop, dropZone } from "./lib/drop";
  import { app, errorText } from "./lib/state.svelte";
  import FolderPlaceholder from "./components/FolderPlaceholder.svelte";
  import Home from "./components/Home.svelte";
  import SettingsDialog from "./components/SettingsDialog.svelte";
  import TabBar from "./components/TabBar.svelte";
  import TextCompare from "./components/TextCompare.svelte";
  import Toasts from "./components/Toasts.svelte";
  import QuestionDialog from "./components/QuestionDialog.svelte";

  onMount(() => {
    void start();
    const offDrop = onFileDrop(dispatchDrop);
    // Drops outside any zone: two paths open a comparison, one goes Home.
    const offApp = dropZone("app", (paths) => {
      if (paths.length === 2) void openPaths(paths[0]!, paths[1]!);
      else if (paths.length === 1) {
        if (!app.homeLeft) app.homeLeft = paths[0]!;
        else app.homeRight = paths[0]!;
        app.activate(0);
      } else app.toast(`Drop one or two items, not ${paths.length}.`);
    });
    return () => {
      offDrop();
      offApp();
    };
  });

  async function start() {
    if (!hasBackend()) {
      app.toast("Not running inside the gocompare app: start it with `make gui-dev`.");
      return;
    }
    try {
      app.settings = await api.settings();
      applyAppearance(app.settings);
      const init = await api.initial();
      app.version = init.version;
      if (init.homeLeft) app.homeLeft = init.homeLeft;
      for (const t of init.tabs ?? []) {
        if (t.kind === "folder") await api.openFolder(t.left, t.right);
        app.open(t);
      }
      if (init.warning) app.toast(init.warning);
    } catch (e) {
      app.toast(errorText(e));
    }
  }

  async function openPaths(left: string, right: string) {
    try {
      const kind = await api.classify(left, right);
      if (kind === "folder") await api.openFolder(left, right);
      app.open({ kind, left, right });
    } catch (e) {
      app.toast(errorText(e));
    }
  }

  function onKeydown(e: KeyboardEvent) {
    const mod = e.metaKey || e.ctrlKey;
    if (mod && e.key.toLowerCase() === "w") {
      e.preventDefault();
      void app.requestClose(app.tabs.active);
    } else if (e.ctrlKey && e.key === "Tab") {
      e.preventDefault();
      app.cycle(e.shiftKey ? -1 : 1);
    } else if (mod && e.key === ",") {
      e.preventDefault();
      app.settingsOpen = true;
    }
  }
</script>

<svelte:window onkeydown={onKeydown} />

<div class="shell" data-drop="app">
  <TabBar />
  <main>
    {#each app.tabs.list as tab (tab.id)}
      <!-- Inactive tabs stay mounted (hidden) so they keep scroll position. -->
      <section class="tab" hidden={tab.id !== app.tabs.active}>
        {#if tab.kind === "home"}
          <Home onopen={openPaths} />
        {:else if tab.kind === "text"}
          <TextCompare {tab} active={tab.id === app.tabs.active} />
        {:else}
          <FolderPlaceholder {tab} />
        {/if}
      </section>
    {/each}
  </main>
</div>

{#if app.settingsOpen && app.settings}
  <SettingsDialog />
{/if}
{#if app.question}
  <QuestionDialog q={app.question} />
{/if}
<Toasts />

<style>
  .shell {
    display: flex;
    flex-direction: column;
    height: 100%;
  }
  main {
    flex: 1;
    min-height: 0;
    position: relative;
  }
  .tab {
    position: absolute;
    inset: 0;
    display: flex;
    flex-direction: column;
  }
  .tab[hidden] {
    display: none;
  }
</style>
