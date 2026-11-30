// Shared app state (Svelte 5 runes).

import { bindTab, closeTab, cycleTab, initialTabs, openTab, updateTab, type Tabs } from "./tabs";
import { bindings, Keymap } from "./keymap";
import type { Settings, TabSpec } from "./types";

const MAC = typeof navigator !== "undefined" && navigator.platform.toLowerCase().includes("mac");

/** Runs a command in a tab; returns true when it handled it. */
export type CommandHandler = (command: string) => boolean;

export type Toast = { id: number; kind: "error" | "info"; text: string };

/** A question shown in a modal dialog; resolves to the chosen button, or null if dismissed. */
export interface Question {
  title: string;
  message: string;
  buttons: string[];
  /** The button Enter chooses. */
  primary?: string;
  /** A button styled as destructive. */
  danger?: string;
  /** Shows a text field with this initial value (see AppState.prompt). */
  input?: string;
  /** Extra detail in a scrollable, selectable box (e.g. a list of errors). */
  detail?: string;
  resolve(choice: string | null, value?: string): void;
}

/** Runs before a tab closes; resolves false to keep it open. */
export type CloseGuard = () => Promise<boolean>;

class AppState {
  tabs = $state<Tabs>(initialTabs());
  settings = $state<Settings | null>(null);
  /** Bumped when compare settings change, so open comparisons re-diff. */
  settingsRev = $state(0);
  /** Tabs with unsaved edits. */
  dirty = $state<Record<number, boolean>>({});
  question = $state<Question | null>(null);
  private guards = new Map<number, CloseGuard>();
  private handlers = new Map<number, CommandHandler>();
  /** The keyboard shortcuts in effect (from the settings). */
  keymap = $derived(
    new Keymap(bindings(this.settings?.keymap.preset ?? "default", this.settings?.keymap.custom ?? {}), MAC),
  );
  settingsOpen = $state(false);
  shortcutsOpen = $state(false);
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
    this.guards.delete(id);
    this.handlers.delete(id);
    if (id in this.dirty) {
      const { [id]: _, ...rest } = this.dirty;
      this.dirty = rest;
    }
  }
  /** Closes a tab after its guard agrees (e.g. unsaved edits were saved or discarded). */
  async requestClose(id: number) {
    const guard = this.guards.get(id);
    if (guard && !(await guard())) return;
    this.close(id);
  }
  setGuard(id: number, guard: CloseGuard | null) {
    if (guard) this.guards.set(id, guard);
    else this.guards.delete(id);
  }
  /** Registers the function that runs commands for a tab (null removes it). */
  setCommands(id: number, h: CommandHandler | null) {
    if (h) this.handlers.set(id, h);
    else this.handlers.delete(id);
  }
  /** Runs a command in the active tab; true when it was handled. */
  runCommand(command: string): boolean {
    return this.handlers.get(this.tabs.active)?.(command) ?? false;
  }
  setDirty(id: number, dirty: boolean) {
    if (!!this.dirty[id] !== dirty) this.dirty = { ...this.dirty, [id]: dirty };
  }

  /** Asks a question in a modal dialog. */
  ask(q: Omit<Question, "resolve">): Promise<string | null> {
    this.question?.resolve(null);
    return new Promise((resolve) => {
      this.question = {
        ...q,
        resolve: (c) => {
          this.question = null;
          resolve(c);
        },
      };
    });
  }
  /**
   * Asks for a line of text; resolves to the text, or null if cancelled
   * (any button other than primary cancels).
   */
  async prompt(q: Omit<Question, "resolve" | "buttons" | "input"> & { value: string; ok: string }): Promise<string | null> {
    this.question?.resolve(null);
    return new Promise((resolve) => {
      this.question = {
        ...q,
        buttons: ["Cancel", q.ok],
        primary: q.ok,
        input: q.value,
        resolve: (c, v) => {
          this.question = null;
          resolve(c === q.ok ? (v ?? "") : null);
        },
      };
    });
  }
  activate(id: number) {
    this.tabs = { ...this.tabs, active: id };
  }
  cycle(delta: number) {
    this.tabs = cycleTab(this.tabs, delta);
  }
  /** Binds a tab to a named session, or unbinds it (null). */
  bind(id: number, session: { id: string; name: string } | null) {
    const next = bindTab(this.tabs, id, session);
    if (next !== this.tabs) this.tabs = next;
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
