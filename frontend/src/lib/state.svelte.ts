// Shared app state (Svelte 5 runes).

import { closeTab, cycleTab, initialTabs, openTab, updateTab, type Tabs } from "./tabs";
import type { Settings, TabSpec } from "./types";

export type Toast = { id: number; kind: "error" | "info"; text: string };

class AppState {
  tabs = $state<Tabs>(initialTabs());
  settings = $state<Settings | null>(null);
  /** Bumped when settings change, so open comparisons reload. */
  settingsRev = $state(0);
  settingsOpen = $state(false);
  toasts = $state<Toast[]>([]);
  homeLeft = $state("");
  homeRight = $state("");
  version = $state("");
  private toastId = 0;

  open(spec: TabSpec) {
    this.tabs = openTab(this.tabs, spec);
  }
  close(id: number) {
    this.tabs = closeTab(this.tabs, id);
  }
  activate(id: number) {
    this.tabs = { ...this.tabs, active: id };
  }
  cycle(delta: number) {
    this.tabs = cycleTab(this.tabs, delta);
  }
  update(id: number, left: string, right: string) {
    this.tabs = updateTab(this.tabs, id, left, right);
  }

  toast(text: string, kind: Toast["kind"] = "error") {
    const id = ++this.toastId;
    this.toasts = [...this.toasts, { id, kind, text }];
    setTimeout(() => this.dismiss(id), kind === "error" ? 8000 : 4000);
  }
  dismiss(id: number) {
    this.toasts = this.toasts.filter((t) => t.id !== id);
  }
}

export const app = new AppState();

export function errorText(e: unknown): string {
  return e instanceof Error ? e.message : String(e);
}
