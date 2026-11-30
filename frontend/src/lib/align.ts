// Alignment decorations for one pane, free of DOM side effects so they can
// be unit-tested.
//
// Each pane's document holds only its own real lines. Gaps opposite the
// other side's lines are block-widget "filler" decorations as tall as those
// rows, so every aligned row has the same height on both sides and both
// panes scroll together (validated in the Phase 0 spike).
//
// Two layers:
//   - rowDecorations: row colours and intra-line highlights. Rebuilt only
//     when a new diff arrives.
//   - layoutDecorations: fillers, collapsed sections (view filters) and, in
//     word-wrap mode, padding that makes a short wrapped line as tall as its
//     partner. Rebuilt cheaply (it touches only gaps and padded lines) when
//     the filter changes or wrapped lines are measured.

import { type Text } from "@codemirror/state";
import { Decoration, type DecorationSet, WidgetType } from "@codemirror/view";
import type { Side } from "./edits";
import { FLAG_MOVED, FLAG_UNIMPORTANT, KIND, type Row, type RowSpans } from "./types";

export type { Side } from "./edits";

const ROW_CLASS: Record<number, string> = {
  [KIND.CHANGED]: "cm-row-changed",
  [KIND.LEFT_ONLY]: "cm-row-left-only",
  [KIND.RIGHT_ONLY]: "cm-row-right-only",
};

/**
 * Row colours and intra-line highlights for one side. With minor on,
 * ignored differences are coloured like real ones instead of muted.
 */
export function rowDecorations(doc: Text, rows: Row[], spans: RowSpans[], side: Side, minor = false): DecorationSet {
  const decos = [];
  const spansByRow = new Map(spans.map((s) => [s.row, side === 1 ? s.left : s.right]));
  const nLines = doc.length === 0 ? 0 : doc.lines;
  for (let i = 0; i < rows.length; i++) {
    const row = rows[i]!;
    const num = row[side];
    if (num === 0 || num > nLines) continue;
    const line = doc.line(num);
    const unimportant = (row[3] & FLAG_UNIMPORTANT) !== 0;
    let cls = ROW_CLASS[row[0]] ?? "";
    if (unimportant) cls = minor ? cls || "cm-row-changed" : (cls + " cm-row-unimportant").trim();
    if (row[3] & FLAG_MOVED) cls += " cm-row-moved";
    if (cls) decos.push(Decoration.line({ class: cls }).range(line.from));

    const markClass = unimportant && !minor ? "cm-intra-minor" : "cm-intra";
    for (const [s, e] of spansByRow.get(i) ?? []) {
      const from = line.from + Math.min(s, line.length);
      const to = line.from + Math.min(e, line.length);
      if (to > from) decos.push(Decoration.mark({ class: markClass }).range(from, to));
    }
  }
  return Decoration.set(decos, true);
}

/** Part of a gap: filler rows [from, to), or a collapsed run of hidden rows. */
export interface Part {
  kind: "filler" | "collapsed";
  from: number;
  to: number;
}

/** A block widget in one pane: one or more parts at one place. */
export interface Block {
  /** 1-based line the block sits above; 0 means below the last line. */
  before: number;
  /** Lines the block replaces (hidden by a filter), 1-based inclusive. */
  replace: [number, number] | null;
  parts: Part[];
}

export interface SideLayout {
  side: Side;
  blocks: Block[];
  /** Row of each 1-based line (hidden lines: their collapsed run's first row). */
  rowOfLine: Int32Array;
  /** Block index holding each row that has no visible line on this side, else -1. */
  rowBlock: Int32Array;
  /**
   * The document is empty, but CodeMirror always shows one line. That line
   * stands in for the first row of the final block, which is made one line
   * shorter.
   */
  phantom: boolean;
}

/** Lays out one side: where fillers and collapsed sections go. */
export function sideLayout(rows: Row[], side: Side, hidden: Uint8Array | null, lineCount: number): SideLayout {
  const blocks: Block[] = [];
  const rowOfLine = new Int32Array(lineCount + 2);
  const rowBlock = new Int32Array(rows.length).fill(-1);
  let parts: Part[] = [];
  const flush = (before: number, replace: [number, number] | null) => {
    for (const p of parts) rowBlock.fill(blocks.length, p.from, p.to);
    blocks.push({ before, replace, parts });
    parts = [];
  };
  for (let i = 0; i < rows.length; ) {
    if (hidden?.[i]) {
      let j = i;
      let first = 0;
      let last = 0;
      for (; j < rows.length && hidden[j]; j++) {
        const num = rows[j]![side];
        if (num) {
          if (!first) first = num;
          last = num;
          rowOfLine[num] = i;
        }
      }
      parts.push({ kind: "collapsed", from: i, to: j });
      if (first) flush(0, [first, last]);
      i = j;
      continue;
    }
    const num = rows[i]![side];
    if (!num) {
      const prev = parts[parts.length - 1];
      if (prev?.kind === "filler" && prev.to === i) prev.to++;
      else parts.push({ kind: "filler", from: i, to: i + 1 });
      i++;
      continue;
    }
    if (parts.length) flush(num, null);
    rowOfLine[num] = i;
    i++;
  }
  if (parts.length) flush(0, null);
  return { side, blocks, rowOfLine, rowBlock, phantom: lineCount === 0 };
}

/**
 * Row heights, as prefix sums: the height of rows [a, b) is sum(a, b). In
 * no-wrap mode every row is one line high.
 */
export class RowHeights {
  private prefix: Float64Array | null;
  constructor(
    readonly lineHeight: number,
    readonly count: number,
    heights?: Float64Array,
  ) {
    if (heights) {
      this.prefix = new Float64Array(count + 1);
      for (let i = 0; i < count; i++) this.prefix[i + 1] = this.prefix[i]! + heights[i]!;
    } else this.prefix = null;
  }
  sum(a: number, b: number): number {
    return this.prefix ? this.prefix[b]! - this.prefix[a]! : (b - a) * this.lineHeight;
  }
  of(row: number): number {
    return this.sum(row, row + 1);
  }
}

/** Height of each part of a block, in pixels. */
export function partHeights(block: Block, heights: RowHeights): number[] {
  return block.parts.map((p) => (p.kind === "collapsed" ? heights.lineHeight : heights.sum(p.from, p.to)));
}

export class GapWidget extends WidgetType {
  constructor(
    readonly block: number, // index in SideLayout.blocks
    readonly parts: Part[],
    readonly heights: number[],
    readonly shrink: number, // the phantom line's height, subtracted from the first part
  ) {
    super();
  }
  eq(o: GapWidget): boolean {
    return (
      o.block === this.block &&
      o.shrink === this.shrink &&
      o.parts.length === this.parts.length &&
      o.parts.every((p, i) => p.kind === this.parts[i]!.kind && p.from === this.parts[i]!.from && p.to === this.parts[i]!.to) &&
      o.heights.every((h, i) => h === this.heights[i])
    );
  }
  toDOM(): HTMLElement {
    const el = document.createElement("div");
    el.className = "cm-gap";
    this.parts.forEach((p, i) => {
      const part = document.createElement("div");
      const h = Math.max(0, this.heights[i]! - (i === 0 ? this.shrink : 0));
      part.style.height = `${h}px`;
      if (p.kind === "filler") part.className = "cm-filler";
      else {
        const n = p.to - p.from;
        part.className = "cm-collapsed";
        part.textContent = `⋯ ${n.toLocaleString()} hidden line${n === 1 ? "" : "s"}`;
        part.style.lineHeight = `${h}px`;
      }
      el.appendChild(part);
    });
    return el;
  }
  get estimatedHeight(): number {
    return this.heights.reduce((a, b) => a + b, 0) - this.shrink;
  }
  ignoreEvent(): boolean {
    return false;
  }
}

/**
 * Fillers, collapsed sections and wrap padding for one side. pads maps a
 * 1-based line number to extra bottom padding in pixels.
 */
export function layoutDecorations(
  doc: Text,
  layout: SideLayout,
  heights: RowHeights,
  pads: Map<number, number> | null = null,
): DecorationSet {
  const decos = [];
  const last = layout.blocks.length - 1;
  layout.blocks.forEach((b, i) => {
    const shrink = layout.phantom && i === last && !b.replace ? heights.lineHeight : 0;
    const widget = new GapWidget(i, b.parts, partHeights(b, heights), shrink);
    if (b.replace) {
      decos.push(Decoration.replace({ widget, block: true }).range(doc.line(b.replace[0]).from, doc.line(b.replace[1]).to));
    } else if (b.before > 0) {
      decos.push(Decoration.widget({ widget, block: true, side: -1 }).range(doc.line(b.before).from));
    } else {
      decos.push(Decoration.widget({ widget, block: true, side: 1 }).range(doc.length));
    }
  });
  if (layout.phantom) decos.push(Decoration.line({ class: "cm-phantom" }).range(0));
  for (const [num, px] of pads ?? []) {
    if (num >= 1 && num <= doc.lines) decos.push(Decoration.line({ attributes: { style: `padding-bottom:${px}px` } }).range(doc.line(num).from));
  }
  return Decoration.set(decos, true);
}

/** Line height in px for a font size; must match --line-h in CSS. */
export const lineHeightFor = (fontSize: number) => Math.round(fontSize * 1.5);

/** A line's kind of change, as the change-kind gutter shows it. */
export type ChangeKind = "changed" | "removed" | "added" | "moved" | "minor";

export const KIND_SYMBOL: Record<ChangeKind, string> = {
  changed: "~",
  removed: "−",
  added: "+",
  moved: "↕",
  minor: "≈",
};

/**
 * Each changed line's kind on one side (1-based line → kind), for the gutter
 * that marks changes without relying on colour. With minor off, ignored
 * differences are "minor".
 */
export function changeKinds(rows: Row[], side: Side, minor = false): Map<number, ChangeKind> {
  const out = new Map<number, ChangeKind>();
  for (const r of rows) {
    const num = r[side];
    if (!num) continue;
    const unimportant = (r[3] & FLAG_UNIMPORTANT) !== 0;
    if (r[0] === KIND.SAME && !unimportant) continue;
    let k: ChangeKind;
    if (unimportant && !minor) k = "minor";
    else if (r[3] & FLAG_MOVED) k = "moved";
    else if (r[0] === KIND.LEFT_ONLY) k = "removed";
    else if (r[0] === KIND.RIGHT_ONLY) k = "added";
    else k = "changed";
    out.set(num, k);
  }
  return out;
}
