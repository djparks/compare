// Pure folder-tree logic for the folder comparison view (no Svelte, no
// DOM), so it can be unit-tested.

import type { FolderCounts, FolderRow, FolderStatus, SideName } from "./types";

export type FolderFilter = "all" | "diffs" | "orphans" | "same" | "newer-left" | "newer-right";

export const FOLDER_FILTERS: { mode: FolderFilter; label: string; title: string }[] = [
  { mode: "all", label: "All", title: "Show everything" },
  { mode: "diffs", label: "Diffs", title: "Show differences and one-sided items" },
  { mode: "orphans", label: "Orphans", title: "Show items on one side only" },
  { mode: "same", label: "Same", title: "Show items that are the same" },
  { mode: "newer-left", label: "Newer ◀", title: "Show files that are newer on the left" },
  { mode: "newer-right", label: "Newer ▶", title: "Show files that are newer on the right" },
];

const DIFFERENT: FolderStatus[] = ["different", "left-only", "right-only", "error"];

/** Whether a row itself (ignoring what's below it) passes a filter. */
export function rowMatches(r: FolderRow, f: FolderFilter): boolean {
  switch (f) {
    case "all":
      return true;
    case "diffs":
      return DIFFERENT.includes(r.status);
    case "orphans":
      return r.status === "left-only" || r.status === "right-only";
    case "same":
      return r.status === "same" || r.status === "unimportant";
    case "newer-left":
      return !r.dir && r.newer === "left";
    case "newer-right":
      return !r.dir && r.newer === "right";
  }
}

/**
 * Which rows pass a filter: a file when it matches, a folder when anything
 * below it passes (or, if it holds nothing, when it matches itself).
 */
export function filterRows(rows: FolderRow[], f: FolderFilter): boolean[] {
  const keep = new Array<boolean>(rows.length).fill(f === "all");
  if (f === "all") return keep;
  for (let i = rows.length - 1; i >= 0; i--) {
    const r = rows[i]!;
    if (!r.dir) {
      keep[i] = rowMatches(r, f);
      continue;
    }
    if (r.end === i + 1) {
      keep[i] = rowMatches(r, f) && f !== "newer-left" && f !== "newer-right";
      continue;
    }
    // Direct children are i+1, then each child's end, and so on.
    for (let j = i + 1; j < r.end; j = rows[j]!.end) {
      if (keep[j]) {
        keep[i] = true;
        break;
      }
    }
  }
  return keep;
}

/** Indices of the rows to draw, in order: kept rows whose folders are all expanded. */
export function visibleRows(rows: FolderRow[], keep: boolean[], expanded: ReadonlySet<string>): number[] {
  const out: number[] = [];
  for (let i = 0; i < rows.length; ) {
    const r = rows[i]!;
    if (!keep[i]) {
      i = r.end;
      continue;
    }
    out.push(i);
    i = r.dir && !expanded.has(r.key) ? r.end : i + 1;
  }
  return out;
}

/** Folders to open at first: those with differences below them. */
export function expandDifferences(rows: FolderRow[]): Set<string> {
  const out = new Set<string>();
  for (const r of rows) {
    if (r.dir && r.left && r.right && r.status !== "same" && r.status !== "unimportant") out.add(r.key);
  }
  return out;
}

export function allFolders(rows: FolderRow[]): Set<string> {
  return new Set(rows.filter((r) => r.dir).map((r) => r.key));
}

/** Index of a row's folder, or -1 at the top level. */
export function parentIndex(rows: FolderRow[], i: number): number {
  const d = rows[i]!.depth;
  for (let j = i - 1; j >= 0; j--) if (rows[j]!.depth < d) return j;
  return -1;
}

/** Joins a root and a slash-separated relative path with the root's separator. */
export function joinPath(root: string, rel: string): string {
  if (!rel) return root;
  const win = root.includes("\\") && !root.includes("/");
  const sep = win ? "\\" : "/";
  const r = root.endsWith(sep) ? root.slice(0, -1) : root;
  return r + sep + (win ? rel.replaceAll("/", "\\") : rel);
}

export function statusLabel(r: Pick<FolderRow, "status" | "newer" | "dir">): string {
  switch (r.status) {
    case "same":
      return "Same";
    case "unimportant":
      return r.dir ? "Only unimportant differences" : "Differs only in unimportant ways";
    case "different":
      if (r.dir) return "Contains differences";
      return r.newer === "left" ? "Different, left is newer" : r.newer === "right" ? "Different, right is newer" : "Different";
    case "left-only":
      return "Only on the left";
    case "right-only":
      return "Only on the right";
    case "error":
      return "Couldn't be read";
  }
}

/** The symbol in the status column. */
export function statusMark(r: Pick<FolderRow, "status" | "newer" | "dir">): string {
  switch (r.status) {
    case "same":
      return "=";
    case "unimportant":
      return "≈";
    case "different":
      return r.dir ? "≠" : r.newer === "left" ? "◀" : r.newer === "right" ? "▶" : "≠";
    case "left-only":
      return "◧";
    case "right-only":
      return "◨";
    case "error":
      return "!";
  }
}

function count(n: number, one: string, many = `${one}s`): string {
  return `${n} ${n === 1 ? one : many}`;
}

/** "3 different, 2 left only, 1 right only", or "All the same". */
export function summarize(c: FolderCounts): string {
  const parts: string[] = [];
  if (c.different) parts.push(`${c.different} different`);
  if (c.leftOnly) parts.push(`${c.leftOnly} left only`);
  if (c.rightOnly) parts.push(`${c.rightOnly} right only`);
  if (c.errors) parts.push(count(c.errors, "error"));
  if (parts.length === 0) {
    const n = c.same + c.unimportant;
    if (n === 0) return "No files";
    return c.unimportant ? `${count(n, "file")} the same (${c.unimportant} with unimportant differences)` : `All ${count(n, "file")} the same`;
  }
  return `${parts.join(", ")} · ${c.same + c.unimportant} same`;
}

/** Whether a row has an item on a side. */
export function hasSide(r: FolderRow, side: SideName): boolean {
  return side === "left" ? r.left !== null : r.right !== null;
}

/** Rows between two visible positions (inclusive), as row indices. */
export function rangeOf(visible: number[], a: number, b: number): number[] {
  const [lo, hi] = a <= b ? [a, b] : [b, a];
  return visible.slice(Math.max(0, lo), hi + 1);
}

/** Drops keys whose folder is also in the list (so a folder isn't copied twice). */
export function topmost(keys: string[]): string[] {
  const sorted = [...new Set(keys)].sort();
  const out: string[] = [];
  for (const k of sorted) {
    const last = out[out.length - 1];
    if (last !== undefined && k.startsWith(last + "/")) continue;
    out.push(k);
  }
  return out;
}

/** "12 files (3.4 MB)" for a plan's copies. */
export function describeActions(actions: { kind: string; size: number; overwrite: boolean }[]): {
  copies: number;
  deletes: number;
  folders: number;
  overwrites: number;
  bytes: number;
} {
  let copies = 0;
  let deletes = 0;
  let folders = 0;
  let overwrites = 0;
  let bytes = 0;
  for (const a of actions) {
    if (a.kind === "copy") {
      copies++;
      bytes += a.size;
      if (a.overwrite) overwrites++;
    } else if (a.kind === "delete" || a.kind === "rmdir") deletes++;
    else if (a.kind === "mkdir") folders++;
  }
  return { copies, deletes, folders, overwrites, bytes };
}
