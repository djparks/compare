// Pure tab-list logic (no Svelte, no DOM) so it can be unit-tested.

import type { Kind, TabSpec } from "./types";

export type HomeTab = { id: 0; kind: "home" };
export type CompareTab = { id: number; kind: Kind; left: string; right: string; session?: string; title?: string };
export type Tab = HomeTab | CompareTab;

export interface Tabs {
  list: Tab[];
  active: number; // id of the active tab
  nextId: number;
}

export const HOME: HomeTab = { id: 0, kind: "home" };

export function initialTabs(): Tabs {
  return { list: [HOME], active: 0, nextId: 1 };
}

/**
 * Opens a comparison, or focuses its tab if it's already open: the same
 * named session, or (without one) any tab of the same kind and paths.
 */
export function openTab(t: Tabs, spec: TabSpec): Tabs {
  const existing = t.list.find((tab) =>
    tab.kind === "home"
      ? false
      : spec.session
        ? tab.session === spec.session
        : tab.kind === spec.kind && tab.left === spec.left && tab.right === spec.right,
  );
  if (existing) return { ...t, active: existing.id };
  const tab: CompareTab = { id: t.nextId, ...spec };
  return { list: [...t.list, tab], active: tab.id, nextId: t.nextId + 1 };
}

/** Closes a tab (never Home); focus moves to its right neighbour, else left. */
export function closeTab(t: Tabs, id: number): Tabs {
  const i = t.list.findIndex((tab) => tab.id === id);
  if (i <= 0) return t; // missing, or Home
  const list = t.list.filter((tab) => tab.id !== id);
  let active = t.active;
  if (active === id) active = (list[i] ?? list[i - 1] ?? HOME).id;
  return { ...t, list, active };
}

/** Moves focus by delta tabs, wrapping around. */
export function cycleTab(t: Tabs, delta: number): Tabs {
  const i = t.list.findIndex((tab) => tab.id === t.active);
  const n = t.list.length;
  const next = t.list[(((i + delta) % n) + n) % n];
  return next ? { ...t, active: next.id } : t;
}

/**
 * Binds a tab to a named session (or, with null, unbinds it). Returns t
 * itself when nothing changes, so code that watches the tab isn't woken.
 */
export function bindTab(t: Tabs, id: number, session: { id: string; name: string } | null): Tabs {
  const tab = t.list.find((x) => x.id === id);
  if (!tab || tab.kind === "home" || (tab.session === session?.id && tab.title === session?.name)) return t;
  return {
    ...t,
    list: t.list.map((tab) =>
      tab.id === id && tab.kind !== "home" ? { ...tab, session: session?.id, title: session?.name } : tab,
    ),
  };
}

/** Replaces a comparison's paths (e.g. after editing a path or swapping). */
export function updateTab(t: Tabs, id: number, left: string, right: string): Tabs {
  return {
    ...t,
    list: t.list.map((tab) => (tab.id === id && tab.kind !== "home" ? { ...tab, left, right } : tab)),
  };
}

export function baseName(p: string): string {
  const parts = p.split(/[\\/]/).filter(Boolean);
  return parts[parts.length - 1] ?? p;
}

/** Tab label: "a.txt ↔ b.txt", or one name when both sides share it. */
export function tabTitle(tab: Tab): string {
  if (tab.kind === "home") return "Home";
  if (tab.title) return tab.kind === "sync" ? `Sync: ${tab.title}` : tab.title;
  const l = baseName(tab.left);
  const r = baseName(tab.right);
  const title = l === r ? l : `${l} ↔ ${r}`;
  return tab.kind === "sync" ? `Sync: ${title}` : title;
}
