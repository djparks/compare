// Typed access to the Go backend (internal/ui.App) and the Wails runtime.
//
// Wails injects window.go.<package>.<Struct>.<Method> (each returning a
// Promise) and window.runtime. We call them directly instead of using the
// generated wailsjs bindings, so the frontend builds without a Wails run.

import type {
  ApplyOptions,
  ApplyResult,
  BinaryView,
  FileType,
  TableOptions,
  TableView,
  Replacement,
  ConstraintSet,
  FolderAction,
  FolderOpen,
  FolderOptions,
  FolderPlan,
  FolderProgress,
  FolderView,
  PlanRequest,
  DiffData,
  FileChange,
  FormatChange,
  InitialState,
  Kind,
  LineSpans,
  Recent,
  SaveResult,
  SessionInfo,
  Settings,
  SideName,
  SyncChoices,
  TabSpec,
  TextView,
} from "./types";

interface Backend {
  Initial(): Promise<InitialState>;
  Classify(left: string, right: string): Promise<Kind>;
  CompareText(left: string, right: string, session: string): Promise<TextView>;
  CloseText(id: number): Promise<void>;
  Rediff(id: number, edit: TextEdit): Promise<DiffData>;
  BinaryCompare(left: string, right: string): Promise<BinaryView>;
  SaveText(id: number, side: SideName, path: string): Promise<SaveResult>;
  SetFormat(id: number, side: SideName, encoding: string, bom: boolean, lineEnding: string): Promise<FormatChange>;
  ReloadText(id: number, side: SideName | "both", encoding: string): Promise<TextView>;
  LineDiff(left: string, right: string): Promise<LineSpans>;
  BrowseSave(title: string, start: string): Promise<string>;
  OpenFolder(left: string, right: string, kind: Kind, session: string): Promise<FolderOpen>;
  Sessions(): Promise<SessionInfo[]>;
  SaveSession(kind: Kind, compareId: number, name: string, group: string): Promise<SessionInfo>;
  RenameSession(id: string, name: string, group: string): Promise<SessionInfo>;
  DeleteSession(id: string): Promise<void>;
  OpenSession(id: string): Promise<TabSpec>;
  SetTextView(id: number, filter: string, minor: boolean): Promise<void>;
  SetBookmarks(id: number, list: { side: SideName; line: number }[]): Promise<void>;
  CompareTable(req: { left: string; right: string; options: TableOptions | null; filter: string | null; session: string }): Promise<TableView>;
  SaveTableSession(left: string, right: string, opts: TableOptions, filter: string, name: string, group: string): Promise<SessionInfo>;
  SetFolderFilter(id: number, filter: string): Promise<void>;
  SetSyncChoices(id: number, choices: SyncChoices): Promise<void>;
  ScanFolder(id: number, opts: FolderOptions | null): Promise<FolderView>;
  CancelFolder(id: number): Promise<void>;
  CloseFolder(id: number): Promise<void>;
  FolderPlan(id: number, req: PlanRequest): Promise<FolderPlan>;
  FolderApply(id: number, actions: FolderAction[], o: ApplyOptions, title: string): Promise<ApplyResult>;
  FolderRename(id: number, side: SideName, key: string, name: string): Promise<FolderView>;
  FolderMakeDir(id: number, side: SideName, parentKey: string, name: string): Promise<FolderView>;
  FolderTouch(id: number, side: SideName, keys: string[], mode: "now" | "other"): Promise<FolderView>;
  FolderAlign(id: number, leftKey: string, rightKey: string): Promise<FolderView>;
  FolderUnalign(id: number, key: string): Promise<FolderView>;
  Settings(): Promise<Settings>;
  DefaultFileTypes(): Promise<FileType[]>;
  SaveSettings(s: Settings): Promise<Settings>;
  Recent(): Promise<Recent[]>;
  RemoveRecent(kind: Kind, left: string, right: string): Promise<void>;
  ClearRecent(): Promise<void>;
  BrowseFile(title: string, start: string): Promise<string>;
  BrowseFolder(title: string, start: string): Promise<string>;
}

/** What Rediff changes; null keeps it. */
export interface TextEdit {
  left: string | null;
  right: string | null;
  constraints: ConstraintSet | null;
  /** A file type by name; "" picks one by file name. */
  fileType?: string | null;
  replacements?: Replacement[] | null;
}

interface WailsRuntime {
  OnFileDrop(cb: (x: number, y: number, paths: string[]) => void, useDropTarget: boolean): void;
  OnFileDropOff(): void;
  EventsOnMultiple(name: string, cb: (data: unknown) => void, max: number): () => void;
  ClipboardGetText(): Promise<string>;
  ClipboardSetText(text: string): Promise<boolean>;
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
  compareText: (left: string, right: string, session = "") => call((b) => b.CompareText(left, right, session)),
  closeText: (id: number) => call((b) => b.CloseText(id)),
  rediff: (
    id: number,
    left: string | null,
    right: string | null,
    constraints: ConstraintSet | null = null,
    rules: { fileType?: string; replacements?: Replacement[] } = {},
  ) =>
    call((b) =>
      b.Rediff(id, {
        left,
        right,
        constraints,
        fileType: rules.fileType ?? null,
        replacements: rules.replacements ?? null,
      }),
    ),
  binaryCompare: (left: string, right: string) => call((b) => b.BinaryCompare(left, right)),
  saveText: (id: number, side: SideName, path = "") => call((b) => b.SaveText(id, side, path)),
  setFormat: (id: number, side: SideName, encoding: string, bom: boolean, lineEnding: string) =>
    call((b) => b.SetFormat(id, side, encoding, bom, lineEnding)),
  reloadText: (id: number, side: SideName | "both", encoding = "") => call((b) => b.ReloadText(id, side, encoding)),
  lineDiff: (left: string, right: string) => call((b) => b.LineDiff(left, right)),
  browseSave: (title: string, start = "") => call((b) => b.BrowseSave(title, start)),
  openFolder: (left: string, right: string, kind: Kind = "folder", session = "") =>
    call((b) => b.OpenFolder(left, right, kind, session)),
  sessions: () => call((b) => b.Sessions()),
  saveSession: (kind: Kind, compareId: number, name: string, group: string) =>
    call((b) => b.SaveSession(kind, compareId, name, group)),
  renameSession: (id: string, name: string, group: string) => call((b) => b.RenameSession(id, name, group)),
  deleteSession: (id: string) => call((b) => b.DeleteSession(id)),
  openSession: (id: string) => call((b) => b.OpenSession(id)),
  setTextView: (id: number, filter: string, minor: boolean) => call((b) => b.SetTextView(id, filter, minor)),
  setBookmarks: (id: number, list: { side: SideName; line: number }[]) => call((b) => b.SetBookmarks(id, list)),
  compareTable: (left: string, right: string, options: TableOptions | null = null, filter: string | null = null, session = "") =>
    call((b) => b.CompareTable({ left, right, options, filter, session })),
  saveTableSession: (left: string, right: string, opts: TableOptions, filter: string, name: string, group: string) =>
    call((b) => b.SaveTableSession(left, right, opts, filter, name, group)),
  setFolderFilter: (id: number, filter: string) => call((b) => b.SetFolderFilter(id, filter)),
  setSyncChoices: (id: number, choices: SyncChoices) => call((b) => b.SetSyncChoices(id, choices)),
  scanFolder: (id: number, opts: FolderOptions | null = null) => call((b) => b.ScanFolder(id, opts)),
  cancelFolder: (id: number) => call((b) => b.CancelFolder(id)),
  closeFolder: (id: number) => call((b) => b.CloseFolder(id)),
  folderPlan: (id: number, req: PlanRequest) => call((b) => b.FolderPlan(id, req)),
  folderApply: (id: number, actions: FolderAction[], o: ApplyOptions, title: string) =>
    call((b) => b.FolderApply(id, actions, o, title)),
  folderRename: (id: number, side: SideName, key: string, name: string) =>
    call((b) => b.FolderRename(id, side, key, name)),
  folderMakeDir: (id: number, side: SideName, parentKey: string, name: string) =>
    call((b) => b.FolderMakeDir(id, side, parentKey, name)),
  folderTouch: (id: number, side: SideName, keys: string[], mode: "now" | "other") =>
    call((b) => b.FolderTouch(id, side, keys, mode)),
  folderAlign: (id: number, leftKey: string, rightKey: string) => call((b) => b.FolderAlign(id, leftKey, rightKey)),
  folderUnalign: (id: number, key: string) => call((b) => b.FolderUnalign(id, key)),
  settings: () => call((b) => b.Settings()),
  defaultFileTypes: () => call((b) => b.DefaultFileTypes()),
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

/** Listens for files changing on disk; returns a function that stops. */
export function onFileChanged(cb: (c: FileChange) => void): () => void {
  if (!window.runtime?.EventsOnMultiple) return () => {};
  return window.runtime.EventsOnMultiple("file-changed", (d) => cb(d as FileChange), -1);
}

/** Listens for folder scan and operation progress; returns a function that stops. */
export function onFolderProgress(cb: (p: FolderProgress) => void): () => void {
  if (!window.runtime?.EventsOnMultiple) return () => {};
  return window.runtime.EventsOnMultiple("folder-progress", (d) => cb(d as FolderProgress), -1);
}

/**
 * The system clipboard. Wails' runtime works everywhere (navigator.clipboard
 * needs permissions the web view may not grant); the browser API is the
 * fallback when testing in a plain browser.
 */
export const clipboard = {
  async read(): Promise<string> {
    if (window.runtime?.ClipboardGetText) return window.runtime.ClipboardGetText();
    return navigator.clipboard.readText();
  },
  async write(text: string): Promise<void> {
    if (window.runtime?.ClipboardSetText) {
      await window.runtime.ClipboardSetText(text);
      return;
    }
    await navigator.clipboard.writeText(text);
  },
};
