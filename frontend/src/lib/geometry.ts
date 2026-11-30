// Row ↔ pixel mapping for one pane, read from CodeMirror's own layout so it
// is right in word-wrap mode, with collapsed sections, and for rows that are
// filler on this side.
//
// All y values are document coordinates (CodeMirror's block tops: 0 is the
// top of the first line). docTop() converts to scroller coordinates.

import { BlockType, type BlockInfo, type EditorView } from "@codemirror/view";
import { GapWidget, partHeights, type RowHeights, type SideLayout } from "./align";
import type { Row } from "./types";

function subBlocks(b: BlockInfo): readonly BlockInfo[] {
  return Array.isArray(b.type) ? (b.type as readonly BlockInfo[]) : [b];
}

/** Scroller offset of document y = 0 (the content's top padding). */
export function docTop(view: EditorView): number {
  return view.documentTop - view.scrollDOM.getBoundingClientRect().top + view.scrollDOM.scrollTop;
}

export class PaneGeometry {
  constructor(
    readonly view: EditorView,
    readonly layout: SideLayout,
    readonly rows: Row[],
    readonly heights: RowHeights,
  ) {}

  private get side() {
    return this.layout.side;
  }

  /** Top of the text block for 1-based line num (skipping widgets above it). */
  private lineTop(num: number): { top: number; height: number } {
    const line = this.view.state.doc.line(num);
    const b = this.view.lineBlockAt(line.from);
    for (const s of subBlocks(b)) if (s.type === BlockType.Text && s.from <= line.from && line.from <= s.to) return { top: s.top, height: s.height };
    return { top: b.top, height: b.height };
  }

  /** Top of block widget i. */
  private blockTop(i: number): number {
    const blk = this.layout.blocks[i]!;
    const doc = this.view.state.doc;
    if (blk.replace) return this.view.lineBlockAt(doc.line(blk.replace[0]).from).top;
    if (blk.before > 0) {
      const lb = this.view.lineBlockAt(doc.line(blk.before).from);
      for (const s of subBlocks(lb)) if (s.widget instanceof GapWidget && s.widget.block === i) return s.top;
      return lb.top;
    }
    const lb = this.view.lineBlockAt(doc.length);
    for (const s of subBlocks(lb)) if (s.widget instanceof GapWidget && s.widget.block === i) return s.top;
    return lb.bottom;
  }

  /** Document y of the top of a row. */
  rowTop(row: number): number {
    if (row >= this.rows.length) return this.view.contentHeight - this.view.documentPadding.top - this.view.documentPadding.bottom;
    const bi = this.layout.rowBlock[row] ?? -1;
    if (bi < 0) {
      const num = this.rows[row]![this.side];
      return this.lineTop(num).top;
    }
    const blk = this.layout.blocks[bi]!;
    const hs = partHeights(blk, this.heights);
    let y = this.blockTop(bi);
    const shrink = this.layout.phantom && bi === this.layout.blocks.length - 1 && !blk.replace;
    if (shrink && row === 0) return 0; // the phantom line stands for row 0
    if (shrink) y -= this.heights.lineHeight;
    for (let p = 0; p < blk.parts.length; p++) {
      const part = blk.parts[p]!;
      if (row >= part.from && row < part.to) return y + (part.kind === "filler" ? this.heights.sum(part.from, row) : 0);
      y += hs[p]!;
    }
    return y;
  }

  /** The row at document y, and how far into it (0..1). */
  rowAt(y: number): { row: number; frac: number } {
    const n = this.rows.length;
    if (n === 0) return { row: 0, frac: 0 };
    const lb = this.view.lineBlockAtHeight(Math.max(0, y));
    const subs = subBlocks(lb);
    const sub = subs.find((s) => y < s.bottom) ?? subs[subs.length - 1]!;
    const frac = (top: number, h: number) => (h > 0 ? Math.min(1, Math.max(0, (y - top) / h)) : 0);
    const w = sub.widget;
    if (w instanceof GapWidget) {
      const blk = this.layout.blocks[w.block];
      if (blk) {
        let top = sub.top;
        for (let p = 0; p < blk.parts.length; p++) {
          const part = blk.parts[p]!;
          const h = w.heights[p]! - (p === 0 ? w.shrink : 0);
          if (y < top + h || p === blk.parts.length - 1) {
            if (part.kind === "collapsed") return { row: part.from, frac: frac(top, h) };
            // Walk the filler's rows (usually few; wrapped rows vary). With
            // a phantom line, that line is the part's first row.
            let rt = top;
            const r0 = Math.min(part.to - 1, part.from + (p === 0 && w.shrink > 0 ? 1 : 0));
            for (let r = r0; r < part.to; r++) {
              const rh = this.heights.of(r);
              if (y < rt + rh || r === part.to - 1) return { row: r, frac: frac(rt, rh) };
              rt += rh;
            }
          }
          top += h;
        }
      }
    }
    const num = this.view.state.doc.lineAt(Math.min(sub.from, this.view.state.doc.length)).number;
    const row = Math.min(n - 1, this.layout.rowOfLine[num] ?? 0);
    return { row, frac: frac(sub.top, sub.height) };
  }

  /** The rows [first, last] intersecting the visible part of the scroller. */
  visibleRows(): [number, number] {
    const top = this.view.scrollDOM.scrollTop - docTop(this.view);
    const a = this.rowAt(top).row;
    const b = this.rowAt(top + this.view.scrollDOM.clientHeight).row;
    return [a, b];
  }
}
