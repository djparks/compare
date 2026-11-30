// Typed access to the Go backend (internal/ui.App) and the Wails runtime.
//
// Wails injects window.go.<package>.<Struct>.<Method> (each returning a
// Promise) and window.runtime. We call them directly instead of using the
// generated wailsjs bindings, so the frontend builds without a Wails run.

import type { InitialState, Kind, Recent, Settings, TextView } from "./types";

interface Backend {
  Initial(): Promise<InitialState>;
  Classify(left: string, right: string): Promise<Kind>;
  CompareText(left: string, right: string): Promise<TextView>;
  OpenFolder(left: string, right: string): Promise<void>;
  Settings(): Promise<Settings>;
  SaveSettings(s: Settings): Promise<Settings>;
  Recent(): Promise<Recent[]>;
  RemoveRecent(kind: Kind, left: string, right: string): Promise<void>;
  ClearRecent(): Promise<void>;
  BrowseFile(title: string, start: string): Promise<string>;
  BrowseFolder(title: string, start: string): Promise<string>;
}

interface WailsRuntime {
  OnFileDrop(cb: (x: number, y: number, paths: string[]) => void, useDropTarget: boolean): void;
  OnFileDropOff(): void;
}

declare global {
  interface Window {
    go?: { ui?: { App?: Backend } };
    runtime?: WailsRuntime;
  }
}

function backend(): Backend {
  const app = window.go?.ui?.App;
  if (!app) {
    throw new Error("Not running inside the gocompare app (no Go backend). Start it with `make gui-dev`.");
  }
  return app;
}

/** Wails rejects promises with a plain string; normalize to Error. */
async function call<T>(f: (b: Backend) => Promise<T>): Promise<T> {
  try {
    return await f(backend());
  } catch (e) {
    throw e instanceof Error ? e : new Error(String(e));
  }
}

export const api = {
  initial: () => call((b) => b.Initial()),
  classify: (left: string, right: string) => call((b) => b.Classify(left, right)),
  compareText: (left: string, right: string) => call((b) => b.CompareText(left, right)),
  openFolder: (left: string, right: string) => call((b) => b.OpenFolder(left, right)),
  settings: () => call((b) => b.Settings()),
  saveSettings: (s: Settings) => call((b) => b.SaveSettings(s)),
  recent: () => call((b) => b.Recent()),
  removeRecent: (r: Recent) => call((b) => b.RemoveRecent(r.kind, r.left, r.right)),
  clearRecent: () => call((b) => b.ClearRecent()),
  browseFile: (title: string, start = "") => call((b) => b.BrowseFile(title, start)),
  browseFolder: (title: string, start = "") => call((b) => b.BrowseFolder(title, start)),
};

export const hasBackend = () => Boolean(window.go?.ui?.App);

/**
 * Listens for files dropped onto the window. Drop zones are elements with
 * the CSS property `--wails-drop-target: drop`; Wails adds the class
 * `wails-drop-target-active` to the zone under the pointer while dragging.
 */
export function onFileDrop(cb: (x: number, y: number, paths: string[]) => void): () => void {
  if (!window.runtime) return () => {};
  window.runtime.OnFileDrop(cb, true);
  return () => window.runtime?.OnFileDropOff();
}
