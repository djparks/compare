// Copy-to-other-side edits as CodeMirror changes, computed from the aligned
// rows. Pure (no views) so they can be unit-tested.
//
// A pane's document is its file's lines joined with "\n", so the final
// newline isn't in the document (Go keeps that per file). The empty document
// therefore means "no lines"; see lineCount.

import type { ChangeSpec, Text } from "@codemirror/state";
import type { Row } from "./types";

export type Side = 1 | 2; // index of the side's line number in a Row

export const other = (side: Side): Side => (side === 1 ? 2 : 1);

/** Number of file lines in a document: 0 for the empty document. */
export function lineCount(doc: Text): number {
  return doc.length === 0 ? 0 : doc.lines;
}

/** Lines [from, to) (0-based) of a document. */
export function linesOf(doc: Text, from: number, to: number): string[] {
  const out: string[] = [];
  for (let i = from; i < to; i++) out.push(doc.line(i + 1).text);
  return out;
}

/**
 * The change that replaces lines [a, b) (0-based) of doc with lines, or null
 * when nothing changes. Handles insertion (a === b), deletion (no lines),
 * the end of the document, and the empty document.
 */
export function replaceLines(doc: Text, a: number, b: number, lines: string[]): ChangeSpec | null {
  const n = lineCount(doc);
  if (a < 0 || b < a || b > n) throw new RangeError(`replaceLines: bad range [${a}, ${b}) of ${n}`);
  if (a === b && lines.length === 0) return null;
  const start = (i: number) => doc.line(i + 1).from; // 0-based line i
  const end = (i: number) => doc.line(i + 1).to;
  const text = lines.join("\n");
  if (b > a) {
    if (lines.length > 0) {
      const ch = { from: start(a), to: end(b - 1), insert: text };
      return doc.sliceString(ch.from, ch.to) === text ? null : ch;
    }
    if (b < n) return { from: start(a), to: start(b) }; // with the following newline
    if (a > 0) return { from: end(a - 1), to: end(n - 1) }; // with the preceding newline
    return { from: 0, to: doc.length }; // everything
  }
  if (n === 0) return { from: 0, insert: text };
  if (a < n) return { from: start(a), insert: text + "\n" };
  return { from: doc.length, insert: "\n" + text };
}

/**
 * The 0-based line range [a, b) of side that rows [s, e) cover. Rows that are
 * filler on that side contribute nothing; if all are, the range is empty at
 * the insertion point (just after the side's last line before row s).
 */
export function sideRange(rows: Row[], side: Side, s: number, e: number): [number, number] {
  let first = 0;
  let last = 0;
  for (let i = s; i < e; i++) {
    const num = rows[i]![side];
    if (num) {
      if (!first) first = num;
      last = num;
    }
  }
  if (first) return [first - 1, last];
  for (let i = s - 1; i >= 0; i--) {
    const num = rows[i]![side];
    if (num) return [num, num];
  }
  return [0, 0];
}

/**
 * The change to the `to` side's document that makes rows [s, e) there equal
 * to the `from` side's: "Copy to Right/Left" for a section, or for one line
 * with e = s + 1.
 */
export function copyRows(rows: Row[], s: number, e: number, from: Side, src: Text, dst: Text): ChangeSpec | null {
  const [sa, sb] = sideRange(rows, from, s, e);
  const [da, db] = sideRange(rows, other(from), s, e);
  return replaceLines(dst, da, db, linesOf(src, sa, sb));
}

/**
 * The smallest single change that turns text `from` into `to`: the common
 * start and end are left alone. Replacing a whole document instead makes
 * CodeMirror lose its scroll position and the cursor, and makes undo
 * select everything.
 */
export function minimalChange(from: string, to: string): ChangeSpec | null {
  if (from === to) return null;
  let start = 0;
  const max = Math.min(from.length, to.length);
  while (start < max && from.charCodeAt(start) === to.charCodeAt(start)) start++;
  let end = 0;
  while (end < max - start && from.charCodeAt(from.length - 1 - end) === to.charCodeAt(to.length - 1 - end)) end++;
  // Don't split a surrogate pair (an emoji) at either edge.
  const isLow = (s: string, i: number) => i > 0 && i < s.length && (s.charCodeAt(i) & 0xfc00) === 0xdc00;
  while (start > 0 && (isLow(from, start) || isLow(to, start))) start--;
  while (end > 0 && (isLow(from, from.length - end) || isLow(to, to.length - end))) end--;
  return { from: start, to: from.length - end, insert: to.slice(start, to.length - end) };
}

/**
 * "Copy All" as one change per hunk, so lines that are already the same are
 * never touched and the view keeps its place. hunks must cover every row
 * whose text differs (diff.Hunks does, including ignored differences).
 * Ranges refer to the original dst document, as CodeMirror expects.
 */
export function copyAllRows(rows: Row[], hunks: [number, number, ...number[]][], from: Side, src: Text, dst: Text): ChangeSpec[] {
  const out: ChangeSpec[] = [];
  for (const [s, e] of hunks) {
    const ch = copyRows(rows, s, e, from, src, dst);
    if (ch) out.push(ch);
  }
  return out;
}

/** The change that makes dst a copy of src ("Copy All") when no rows are at hand. */
export function copyAll(src: Text, dst: Text): ChangeSpec | null {
  return src.eq(dst) ? null : minimalChange(dst.toString(), src.toString());
}
