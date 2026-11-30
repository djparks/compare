// Alignment decorations for one pane, free of DOM side effects so they can
// be unit-tested.
//
// Each pane's document holds only its own real lines. Gaps opposite the
// other side's lines are block-widget "filler" decorations exactly N line
// heights tall, so every aligned row is one line height on both sides, both
// panes have the same scroll height, and row i sits at y = i * lineHeight in
// each (validated in the Phase 0 spike).

import { type Text } from "@codemirror/state";
import { Decoration, type DecorationSet, WidgetType } from "@codemirror/view";
import { FLAG_UNIMPORTANT, KIND, type Row, type RowSpans } from "./types";

const ROW_CLASS: Record<number, string> = {
  [KIND.CHANGED]: "cm-row-changed",
  [KIND.LEFT_ONLY]: "cm-row-left-only",
  [KIND.RIGHT_ONLY]: "cm-row-right-only",
};

export class FillerWidget extends WidgetType {
  constructor(
    readonly rows: number,
    readonly lineHeight: number,
  ) {
    super();
  }
  eq(other: FillerWidget): boolean {
    return other.rows === this.rows && other.lineHeight === this.lineHeight;
  }
  toDOM(): HTMLElement {
    const el = document.createElement("div");
    el.className = "cm-filler";
    el.style.height = `${this.rows * this.lineHeight}px`;
    return el;
  }
  get estimatedHeight(): number {
    return this.rows * this.lineHeight;
  }
}

export type Side = 1 | 2; // index of this side's line number in a Row

/**
 * Builds the decorations for one side: row backgrounds, intra-line
 * highlights and filler widgets.
 *
 * Invariant (tested): document lines + filler rows === rows.length, so both
 * panes have the same height.
 */
export function buildDecorations(
  doc: Text,
  lineCount: number,
  rows: Row[],
  spans: RowSpans[],
  side: Side,
  lineHeight: number,
): DecorationSet {
  const decos = [];
  const spansByRow = new Map(spans.map((s) => [s.row, side === 1 ? s.left : s.right]));
  let pending = 0; // filler rows waiting to be placed before the next real line
  // CodeMirror always has at least one line; an empty side's single blank
  // line stands in for the first row so the heights still match.
  if (lineCount === 0 && rows.length > 0) pending = -1;

  rows.forEach((row, i) => {
    const num = row[side];
    if (num === 0) {
      pending++;
      return;
    }
    const line = doc.line(num);
    if (pending > 0) {
      decos.push(Decoration.widget({ widget: new FillerWidget(pending, lineHeight), block: true, side: -1 }).range(line.from));
      pending = 0;
    }
    const unimportant = (row[3] & FLAG_UNIMPORTANT) !== 0;
    let cls = ROW_CLASS[row[0]] ?? "";
    if (unimportant) cls = (cls + " cm-row-unimportant").trim();
    if (cls) decos.push(Decoration.line({ class: cls }).range(line.from));

    for (const [s, e] of spansByRow.get(i) ?? []) {
      const from = line.from + Math.min(s, line.length);
      const to = line.from + Math.min(e, line.length);
      if (to > from) decos.push(Decoration.mark({ class: unimportant ? "cm-intra-minor" : "cm-intra" }).range(from, to));
    }
  });
  if (pending > 0) {
    decos.push(Decoration.widget({ widget: new FillerWidget(pending, lineHeight), block: true, side: 1 }).range(doc.length));
  }
  return Decoration.set(decos, true);
}

/** Line height in px for a font size; must match --line-h in CSS. */
export const lineHeightFor = (fontSize: number) => Math.round(fontSize * 1.5);
