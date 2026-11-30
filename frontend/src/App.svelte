<script lang="ts">
  import { onMount } from "svelte";
  import { api, hasBackend, onFileDrop } from "./lib/api";
  import { applyAppearance } from "./lib/appearance";
  import { dispatchDrop, dropZone } from "./lib/drop";
  import { app, errorText } from "./lib/state.svelte";
  import type { Kind } from "./lib/types";
  import FolderCompare from "./components/FolderCompare.svelte";
  import FolderSync from "./components/FolderSync.svelte";
  import TableCompare from "./components/TableCompare.svelte";
  import ShortcutsDialog from "./components/ShortcutsDialog.svelte";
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
      for (const t of init.tabs ?? []) app.open(t);
      if (init.warning) app.toast(init.warning);
    } catch (e) {
      app.toast(errorText(e));
    }
  }

  async function openPaths(left: string, right: string, want?: Kind) {
    try {
      const kind = await api.classify(left, right);
      if (want === "sync" && kind !== "folder") {
        app.toast("Choose two folders to sync.");
        return;
      }
      app.open({ kind: want === "sync" ? "sync" : kind, left, right });
    } catch (e) {
      app.toast(errorText(e));
    }
  }

  // One place turns keys into commands (Settings › Keyboard). It listens
  // in the capture phase, so app shortcuts win over the editor's own
  // bindings; commands go to the active tab unless they're global.
  function onKeydown(e: KeyboardEvent) {
    if (app.settingsOpen || app.question || document.querySelector("dialog[open]")) return;
    const cmd = app.keymap.command(e);
    if (!cmd) return;
    let handled = true;
    switch (cmd) {
      case "tab.close":
        void app.requestClose(app.tabs.active);
        break;
      case "tab.next":
        app.cycle(1);
        break;
      case "tab.prev":
        app.cycle(-1);
        break;
      case "settings":
        app.settingsOpen = true;
        break;
      case "help.shortcuts":
        app.shortcutsOpen = true;
        break;
      default:
        handled = app.runCommand(cmd);
    }
    if (handled) {
      e.preventDefault();
      e.stopPropagation();
    } else if (cmd === "reload") {
      e.preventDefault(); // ⌘R / F5 would reload the whole web view
    }
  }
</script>

<svelte:window onkeydowncapture={onKeydown} />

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
        {:else if tab.kind === "table"}
          <TableCompare {tab} />
        {:else if tab.kind === "folder"}
          <FolderCompare {tab} active={tab.id === app.tabs.active} />
        {:else}
          <FolderSync {tab} />
        {/if}
      </section>
    {/each}
  </main>
</div>

{#if app.settingsOpen && app.settings}
  <SettingsDialog />
{/if}
{#if app.shortcutsOpen}
  <ShortcutsDialog onclose={() => (app.shortcutsOpen = false)} />
{/if}
{#if app.question}
  {#key app.question}
    <QuestionDialog q={app.question} />
  {/key}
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
