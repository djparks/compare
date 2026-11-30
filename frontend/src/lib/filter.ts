// View filters and difference navigation, as pure functions over rows and
// hunks (no DOM) so they can be unit-tested.

import type { Hunk } from "./types";

/** BC's toolbar filters: everything, differences only, same only, or differences with context. */
export type FilterMode = "all" | "diffs" | "same" | "context";

export interface ViewFilter {
  mode: FilterMode;
  /** Unchanged rows shown around each difference in "context" mode. */
  context: number;
  /**
   * BC's "Minor" toggle: when on, unimportant (ignored) differences count as
   * differences for navigation and filtering; when off they are skipped.
   */
  minor: boolean;
}

/** The hunks that count as differences under the Minor setting. */
export function countedHunks(hunks: Hunk[], minor: boolean): Hunk[] {
  return minor ? hunks : hunks.filter((h) => h[2] === 0);
}

/**
 * Which rows the filter hides (1 = hidden), or null when every row shows.
 * Only "counted" hunks are differences here, so with Minor off an ignored
 * difference is treated as same.
 */
export function hiddenRows(rowCount: number, counted: Hunk[], f: ViewFilter): Uint8Array | null {
  if (f.mode === "all" || rowCount === 0) return null;
  const hidden = new Uint8Array(rowCount);
  if (f.mode === "same") {
    for (const [s, e] of counted) hidden.fill(1, s, e);
  } else {
    hidden.fill(1);
    const pad = f.mode === "context" ? Math.max(0, f.context) : 0;
    for (const [s, e] of counted) hidden.fill(0, Math.max(0, s - pad), Math.min(rowCount, e + pad));
  }
  return hidden.includes(1) ? hidden : null;
}

/** Runs of hidden rows as [start, end) pairs. */
export function hiddenRuns(hidden: Uint8Array | null): [number, number][] {
  const runs: [number, number][] = [];
  if (!hidden) return runs;
  for (let i = 0; i < hidden.length; ) {
    if (!hidden[i]) {
      i++;
      continue;
    }
    const s = i;
    while (i < hidden.length && hidden[i]) i++;
    runs.push([s, i]);
  }
  return runs;
}

/** Index of the hunk containing row, or -1. Hunks are sorted and disjoint. */
export function hunkAt(hunks: Hunk[], row: number): number {
  let lo = 0;
  let hi = hunks.length - 1;
  while (lo <= hi) {
    const mid = (lo + hi) >> 1;
    const h = hunks[mid]!;
    if (row < h[0]) hi = mid - 1;
    else if (row >= h[1]) lo = mid + 1;
    else return mid;
  }
  return -1;
}

/** First hunk starting after row (row -1 = before everything), or -1. */
export function nextHunk(hunks: Hunk[], row: number): number {
  const i = hunks.findIndex((h) => h[0] > row);
  return i;
}

/** Last hunk ending at or before row, so from inside hunk k it is k - 1; or -1. */
export function prevHunk(hunks: Hunk[], row: number): number {
  for (let i = hunks.length - 1; i >= 0; i--) if (hunks[i]![1] <= row) return i;
  return -1;
}

/** Index of the first hunk overlapping rows [from, to), for drawing only visible ones. */
export function firstHunkFrom(hunks: Hunk[], from: number): number {
  let lo = 0;
  let hi = hunks.length;
  while (lo < hi) {
    const mid = (lo + hi) >> 1;
    if (hunks[mid]![1] <= from) lo = mid + 1;
    else hi = mid;
  }
  return lo;
}
