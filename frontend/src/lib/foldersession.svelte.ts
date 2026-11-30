// One open folder comparison on the Go side, shared by the folder compare
// and sync tabs: opening, scanning and running operations with progress.

import { api, onFolderProgress } from "./api";
import { formatSize } from "./format";
import { app, errorText } from "./state.svelte";
import type {
  ApplyOptions,
  ApplyResult,
  FolderAction,
  FolderOpen,
  FolderOptions,
  FolderProgress,
  FolderView,
  Kind,
} from "./types";

export interface Busy {
  title: string;
  progress: FolderProgress | null;
  /** Whether Cancel stops it (renames and the like are quick and aren't cancellable). */
  cancellable: boolean;
}

export class FolderSession {
  id = $state(0);
  view = $state<FolderView | null>(null);
  busy = $state<Busy | null>(null);
  error = $state("");
  private paths = ["", ""];

  constructor(private kind: Kind) {}

  /** What opening restored from the session (filter, sync choices, …). */
  opened: FolderOpen | null = null;

  /**
   * Registers the comparison (again, if the paths changed), restoring its
   * session: the named session given, or the pair's auto-saved one.
   */
  async open(left: string, right: string, session = ""): Promise<boolean> {
    if (this.id && this.paths[0] === left && this.paths[1] === right) return true;
    this.close();
    try {
      const o = await api.openFolder(left, right, this.kind, session);
      this.id = o.id;
      this.opened = o;
      this.paths = [left, right];
      this.error = "";
      if (o.notice) app.toast(o.notice, "info");
      return true;
    } catch (e) {
      this.error = errorText(e);
      this.view = null;
      return false;
    }
  }

  close() {
    if (this.id) void api.closeFolder(this.id).catch(() => {});
    this.id = 0;
    this.paths = ["", ""];
  }

  /** Runs a Go call with the progress overlay, routing its errors to a toast. */
  async run<T>(title: string, f: () => Promise<T>, cancellable = true): Promise<T | null> {
    if (this.busy) {
      app.toast("Wait for the current operation to finish.", "info");
      return null;
    }
    this.busy = { title, progress: null, cancellable };
    const off = onFolderProgress((p) => {
      if (p.id === this.id && this.busy) this.busy = { ...this.busy, progress: p };
    });
    try {
      return await f();
    } catch (e) {
      const msg = errorText(e);
      if (msg !== "cancelled") app.toast(msg);
      else app.toast("Cancelled.", "info");
      return null;
    } finally {
      off();
      this.busy = null;
    }
  }

  /** Compares the folders (with new options, if given). */
  async scan(opts: FolderOptions | null = null): Promise<FolderView | null> {
    if (!this.id) return null;
    const v = await this.run("Comparing folders", () => api.scanFolder(this.id, opts));
    if (v) {
      this.view = v;
      this.error = "";
      if (v.notice) app.toast(v.notice, "info");
    }
    return v;
  }

  /** Replaces the view after a quick operation (rename, touch, align, …). */
  async update(title: string, f: () => Promise<FolderView>): Promise<boolean> {
    const v = await this.run(title, f, false);
    if (!v) return false;
    this.view = v;
    if (v.notice) app.toast(v.notice);
    return true;
  }

  cancel() {
    if (this.id) void api.cancelFolder(this.id);
  }

  /** Runs planned actions, then reports what happened (unless quiet). */
  async apply(actions: FolderAction[], o: ApplyOptions, title: string, quiet = false): Promise<ApplyResult | null> {
    const res = await this.run(title, () => api.folderApply(this.id, actions, o, title));
    if (!res) return null;
    this.view = res.view;
    if (!quiet) await report(res, title);
    return res;
  }
}

/** Tells the user how a run went: a toast, or a dialog listing the errors. */
export async function report(res: ApplyResult, title: string) {
  const s = res.summary;
  const parts: string[] = [];
  if (s.copied) parts.push(`copied ${s.copied} ${s.copied === 1 ? "file" : "files"} (${formatSize(s.bytes)})`);
  if (s.created) parts.push(`created ${s.created} ${s.created === 1 ? "folder" : "folders"}`);
  if (s.deleted) parts.push(`deleted ${s.deleted} ${s.deleted === 1 ? "item" : "items"}`);
  if (s.skipped) parts.push(`skipped ${s.skipped}`);
  const text = parts.length ? parts.join(", ") : "nothing to do";
  if (!s.errors) {
    app.toast(`${title}: ${text[0]!.toUpperCase()}${text.slice(1)}.`, "info");
    return;
  }
  const failed = res.outcomes.filter((o) => o.err);
  const lines = failed.slice(0, 50).map((o) => `${o.action.rel}: ${o.err}`);
  if (failed.length > 50) lines.push(`…and ${failed.length - 50} more`);
  await app.ask({
    title: `${title}: ${s.errors} ${s.errors === 1 ? "error" : "errors"}`,
    message: `It ${text} and kept going after the errors below.${res.log ? `\nThe log is in ${res.log}` : ""}`,
    detail: lines.join("\n"),
    buttons: ["OK"],
    primary: "OK",
  });
}
