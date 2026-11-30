// The user's alignments ("Align With") and isolations ("Isolate") for one
// comparison, by 1-based line numbers, kept in step with edits. Pure: no
// views, so it can be unit-tested.
//
// Conflicts resolve as "newest wins" (Plan.md 4.10): a new alignment
// removes older alignments that share a line with it or cross it, and
// isolations on its lines; a new isolation removes alignments on its lines.

import type { ChangeSet, Text } from "@codemirror/state";
import type { Side } from "./edits";
import type { ConstraintSet } from "./types";

/** A run of lines [first, last], 1-based, inclusive. */
export type Range = [number, number];

export interface Anchor {
  id: number;
  left: Range;
  right: Range;
}

export interface Isolation {
  id: number;
  side: Side;
  lines: Range;
}

const NAMES = { 1: "left", 2: "right" } as const;

const overlaps = (a: Range, b: Range) => a[0] <= b[1] && b[0] <= a[1];

function conflict(a: { left: Range; right: Range }, b: { left: Range; right: Range }): boolean {
  if (overlaps(a.left, b.left) || overlaps(a.right, b.right)) return true;
  return a.left[0] < b.left[0] !== a.right[0] < b.right[0]; // crossing
}

/** Removes lines r from isolation ranges, splitting a range if needed. */
function subtract(isos: Isolation[], side: Side, r: Range, newId: () => number): Isolation[] {
  const out: Isolation[] = [];
  for (const iso of isos) {
    if (iso.side !== side || !overlaps(iso.lines, r)) {
      out.push(iso);
      continue;
    }
    if (iso.lines[0] < r[0]) out.push({ ...iso, lines: [iso.lines[0], r[0] - 1] });
    if (iso.lines[1] > r[1]) out.push({ id: newId(), side, lines: [r[1] + 1, iso.lines[1]] });
  }
  return out;
}

/**
 * Whether an edit deleted the line spanning [from, to] of the old document:
 * the line and its newline (before or after) are both gone. Clearing a
 * line's text keeps the line.
 */
function lineDeleted(changes: ChangeSet, from: number, to: number): boolean {
  let deleted = false;
  changes.iterChangedRanges((fromA, toA) => {
    if ((fromA <= from && toA > to) || (fromA < from && toA >= to)) deleted = true;
  });
  return deleted;
}

/** Where a range of lines ends up after an edit, or null if all its lines were deleted. */
export function mapRange(r: Range, changes: ChangeSet, oldDoc: Text, newDoc: Text): Range | null {
  const survivor = (n: number): number | null => {
    if (n < 1 || n > oldDoc.lines) return null;
    const line = oldDoc.line(n);
    if (lineDeleted(changes, line.from, line.to)) return null;
    // Map the line start past text inserted there, so typing at the start
    // of the line or inserting whole lines above it keeps the right line.
    return newDoc.lineAt(changes.mapPos(line.from, 1)).number;
  };
  let first: number | null = null;
  for (let n = r[0]; n <= r[1] && first === null; n++) first = survivor(n);
  if (first === null) return null;
  let last: number | null = null;
  for (let n = r[1]; n >= r[0] && last === null; n--) last = survivor(n);
  return [Math.min(first, last!), Math.max(first, last!)];
}

export class ConstraintModel {
  anchors: Anchor[] = [];
  isolations: Isolation[] = [];
  private next = 1;
  private newId = () => this.next++;

  /** Replaces everything with a set from the backend. */
  load(cs: ConstraintSet | null | undefined) {
    this.anchors = (cs?.anchors ?? []).map((a) => ({ id: this.newId(), left: [...a.left], right: [...a.right] }));
    this.isolations = (cs?.isolations ?? []).map((i) => ({
      id: this.newId(),
      side: i.side === "left" ? 1 : 2,
      lines: [...i.lines],
    }));
  }

  /** The set to send to the backend, oldest first (newest wins there too). */
  toJSON(): ConstraintSet {
    const byId = <T extends { id: number }>(xs: T[]) => [...xs].sort((a, b) => a.id - b.id);
    return {
      anchors: byId(this.anchors).map((a) => ({ left: [...a.left], right: [...a.right] })),
      isolations: byId(this.isolations).map((i) => ({ side: NAMES[i.side], lines: [...i.lines] })),
    };
  }

  get empty(): boolean {
    return this.anchors.length === 0 && this.isolations.length === 0;
  }

  /** Aligns left lines with right lines. Returns how many older constraints it replaced. */
  addAnchor(left: Range, right: Range): number {
    const a: Anchor = { id: this.newId(), left, right };
    const before = this.anchors.length + this.isolations.length;
    this.anchors = this.anchors.filter((b) => !conflict(a, b));
    this.isolations = subtract(this.isolations, 1, left, this.newId);
    this.isolations = subtract(this.isolations, 2, right, this.newId);
    const removed = before - this.anchors.length - this.isolations.length;
    this.anchors.push(a);
    return Math.max(0, removed);
  }

  /** Isolates lines on one side. Returns how many alignments it replaced. */
  addIsolation(side: Side, lines: Range): number {
    const before = this.anchors.length;
    this.anchors = this.anchors.filter((a) => !overlaps(side === 1 ? a.left : a.right, lines));
    // Merge with isolations it touches or adjoins.
    let merged: Range = [...lines];
    this.isolations = this.isolations.filter((i) => {
      if (i.side !== side || i.lines[0] > merged[1] + 1 || i.lines[1] < merged[0] - 1) return true;
      merged = [Math.min(merged[0], i.lines[0]), Math.max(merged[1], i.lines[1])];
      return false;
    });
    this.isolations.push({ id: this.newId(), side, lines: merged });
    return before - this.anchors.length;
  }

  anchorAt(side: Side, line: number): Anchor | undefined {
    return this.anchors.find((a) => overlaps(side === 1 ? a.left : a.right, [line, line]));
  }

  isolationAt(side: Side, line: number): Isolation | undefined {
    return this.isolations.find((i) => i.side === side && overlaps(i.lines, [line, line]));
  }

  remove(id: number) {
    this.anchors = this.anchors.filter((a) => a.id !== id);
    this.isolations = this.isolations.filter((i) => i.id !== id);
  }

  clear() {
    this.anchors = [];
    this.isolations = [];
  }

  /**
   * Moves one side's constraints through an edit of that side. Returns how
   * many were dropped because all their lines on that side were deleted.
   */
  mapSide(side: Side, changes: ChangeSet, oldDoc: Text, newDoc: Text): number {
    let dropped = 0;
    this.anchors = this.anchors.filter((a) => {
      const r = mapRange(side === 1 ? a.left : a.right, changes, oldDoc, newDoc);
      if (!r) {
        dropped++;
        return false;
      }
      if (side === 1) a.left = r;
      else a.right = r;
      return true;
    });
    this.isolations = this.isolations.filter((i) => {
      if (i.side !== side) return true;
      const r = mapRange(i.lines, changes, oldDoc, newDoc);
      if (!r) {
        dropped++;
        return false;
      }
      i.lines = r;
      return true;
    });
    return dropped;
  }

  /**
   * Gutter markers for one side: for each marked line, CSS classes saying
   * what it is and where in its block it sits.
   */
  markers(side: Side): Map<number, string> {
    const out = new Map<number, string>();
    const mark = (r: Range, kind: string) => {
      for (let n = r[0]; n <= r[1]; n++) {
        const pos = r[0] === r[1] ? "mk-single" : n === r[0] ? "mk-first" : n === r[1] ? "mk-last" : "mk-mid";
        out.set(n, `${kind} ${pos}`);
      }
    };
    for (const a of this.anchors) mark(side === 1 ? a.left : a.right, "mk-anchor");
    for (const i of this.isolations) if (i.side === side) mark(i.lines, "mk-iso");
    return out;
  }
}

/** "line 12" or "lines 12–15". */
export function describeRange(r: Range): string {
  return r[0] === r[1] ? `line ${r[0]}` : `lines ${r[0]}–${r[1]}`;
}
