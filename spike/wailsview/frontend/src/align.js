// Alignment decorations, kept free of DOM side effects so they can be tested
// in Node (npm test).

import { Decoration, WidgetType } from "@codemirror/view";

export const LINE_H = 20; // px, must match --line-h in style.css

export const KIND = { SAME: 0, CHANGED: 1, LEFT_ONLY: 2, RIGHT_ONLY: 3 };

const ROW_CLASS = {
  [KIND.CHANGED]: "cm-row-changed",
  [KIND.LEFT_ONLY]: "cm-row-left-only",
  [KIND.RIGHT_ONLY]: "cm-row-right-only",
};

export class FillerWidget extends WidgetType {
  constructor(rows) {
    super();
    this.rows = rows;
  }
  eq(other) {
    return other.rows === this.rows;
  }
  toDOM() {
    const el = document.createElement("div");
    el.className = "cm-filler";
    el.style.height = `${this.rows * LINE_H}px`;
    return el;
  }
  get estimatedHeight() {
    return this.rows * LINE_H;
  }
}

// buildDecorations returns line backgrounds and filler widgets for one side.
// side is 1 (left) or 2 (right): the index of the line number in each row
// ([kind, leftNum, rightNum], 0 = filler).
//
// Invariant (tested): document lines + filler rows === rows.length, so both
// panes have the same height and row i sits at y = i * LINE_H in each.
export function buildDecorations(doc, lineCount, rows, side) {
  const decos = [];
  let pending = 0; // filler rows waiting to be placed before the next real line
  // CodeMirror always has at least one line; an empty side's single blank
  // line stands in for the first row so the heights still match.
  if (lineCount === 0 && rows.length > 0) pending = -1;

  for (const row of rows) {
    const num = row[side];
    if (num === 0) {
      pending++;
      continue;
    }
    const line = doc.line(num);
    if (pending > 0) {
      decos.push(Decoration.widget({ widget: new FillerWidget(pending), block: true, side: -1 }).range(line.from));
      pending = 0;
    }
    const cls = ROW_CLASS[row[0]];
    if (cls) decos.push(Decoration.line({ class: cls }).range(line.from));
  }
  if (pending > 0) {
    decos.push(Decoration.widget({ widget: new FillerWidget(pending), block: true, side: 1 }).range(doc.length));
  }
  return Decoration.set(decos, true);
}

// diffStarts returns the row index of the first row of each difference block.
export function diffStarts(rows) {
  const out = [];
  rows.forEach((r, i) => {
    if (r[0] !== KIND.SAME && (i === 0 || rows[i - 1][0] === KIND.SAME)) out.push(i);
  });
  return out;
}

// fromAlignedRows converts "gocompare diff --json" output (browser-only mode)
// into the compact View the Go backend sends.
export function fromAlignedRows(j) {
  const left = [], right = [];
  const rows = (j.rows || []).map((r) => {
    if (r.left) left[r.left.num - 1] = r.left.text;
    if (r.right) right[r.right.num - 1] = r.right.text;
    const kind = { same: 0, changed: 1, "left-only": 2, "right-only": 3 }[r.kind];
    return [kind, r.left ? r.left.num : 0, r.right ? r.right.num : 0];
  });
  return { leftName: j.left.path, rightName: j.right.path, left, right, rows, diffMillis: null };
}
