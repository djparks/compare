import { Text } from "@codemirror/state";
import type { Decoration } from "@codemirror/view";
import { describe, expect, it } from "vitest";
import {
  GapWidget,
  layoutDecorations,
  lineHeightFor,
  RowHeights,
  rowDecorations,
  sideLayout,
  type Side,
} from "../src/lib/align";
import { countedHunks, hiddenRows, type ViewFilter } from "../src/lib/filter";
import type { Hunk, Row, RowSpans } from "../src/lib/types";

const LH = 20;
const docOf = (lines: string[]) => Text.of(lines.length ? lines : [""]);

/**
 * Visual height of one side in line heights: visible document lines plus
 * block widgets. Replaced (hidden) lines don't count; their widget does.
 */
function visualRows(lines: string[], rows: Row[], side: Side, hidden: Uint8Array | null = null, heights?: Float64Array) {
  const doc = docOf(lines);
  const layout = sideLayout(rows, side, hidden, lines.length);
  const h = new RowHeights(LH, rows.length, heights);
  let px = 0;
  let replacedLines = 0;
  layoutDecorations(doc, layout, h).between(0, doc.length, (from, to, deco: Decoration) => {
    const spec = deco.spec as { block?: boolean; widget?: GapWidget };
    if (spec.block && spec.widget) {
      px += spec.widget.estimatedHeight;
      if (to > from || spec.widget.parts.length === 0) replacedLines += doc.lineAt(to).number - doc.lineAt(from).number + 1;
    }
  });
  // Lines whose own height counts: a wrapped row's padding is applied to
  // the line itself, so it's rows' heights for visible lines.
  let linePx = 0;
  for (let n = 1; n <= doc.lines; n++) {
    const r = layout.rowOfLine[n]!;
    if (lines.length === 0) linePx += LH;
    else if (!hidden?.[r]) linePx += h.of(r);
  }
  return { total: px + linePx, layout, replacedLines };
}

/** Both sides must be exactly as tall (the alignment invariant). */
function check(left: string[], right: string[], rows: Row[], hidden: Uint8Array | null = null, heights?: Float64Array) {
  const l = visualRows(left, rows, 1, hidden, heights).total;
  const r = visualRows(right, rows, 2, hidden, heights).total;
  expect(l, "left vs right").toBeCloseTo(r, 6);
  return l;
}

const BC: [string[], string[], Row[]] = [
  ["Gibberish", "1", "2", "3", "4"],
  ["Gibberish", "1", "2", "5", "4"],
  [[0, 1, 1, 0], [0, 2, 2, 0], [0, 3, 3, 0], [1, 4, 4, 0], [0, 5, 5, 0]],
];

describe("sideLayout", () => {
  it("keeps the Beyond Compare example level", () => {
    expect(check(...BC)).toBe(5 * LH);
  });

  it("handles the isolated form (left-only then right-only)", () => {
    const rows: Row[] = [[0, 1, 1, 0], [0, 2, 2, 0], [0, 3, 3, 0], [2, 4, 0, 0], [3, 0, 4, 0], [0, 5, 5, 0]];
    expect(check(BC[0], BC[1], rows)).toBe(6 * LH);
  });

  it("places filler at the start and end", () => {
    expect(check(["b"], ["a", "b", "c"], [[3, 0, 1, 0], [0, 1, 2, 0], [3, 0, 3, 0]])).toBe(3 * LH);
  });

  it("handles an empty side (the phantom line)", () => {
    expect(check([], ["x", "y"], [[3, 0, 1, 0], [3, 0, 2, 0]])).toBe(2 * LH);
    expect(check(["x", "y", "z"], [], [[2, 1, 0, 0], [2, 2, 0, 0], [2, 3, 0, 0]])).toBe(3 * LH);
    expect(check([], [], [])).toBe(LH);
  });

  it("maps lines to rows and filler rows to blocks", () => {
    const { layout } = visualRows(["b"], [[3, 0, 1, 0], [0, 1, 2, 0], [3, 0, 3, 0]], 1);
    expect(layout.rowOfLine[1]).toBe(1);
    expect([...layout.rowBlock]).toEqual([0, -1, 1]);
    expect(layout.blocks.map((b) => b.before)).toEqual([1, 0]);
  });

  it("stays level with collapsed sections for every filter", () => {
    // same ×3, change, same ×4, left-only, right-only ×2, same ×3
    const rows: Row[] = [];
    let l = 0;
    let r = 0;
    const push = (kind: number, hasL: boolean, hasR: boolean) => rows.push([kind, hasL ? ++l : 0, hasR ? ++r : 0, 0]);
    for (let i = 0; i < 3; i++) push(0, true, true);
    push(1, true, true);
    for (let i = 0; i < 4; i++) push(0, true, true);
    push(2, true, false);
    push(3, false, true);
    push(3, false, true);
    for (let i = 0; i < 3; i++) push(0, true, true);
    const left = Array.from({ length: l }, (_, i) => `L${i}`);
    const right = Array.from({ length: r }, (_, i) => `R${i}`);
    const hunks: Hunk[] = [[3, 4, 0], [8, 11, 0]];
    for (const mode of ["all", "diffs", "same", "context"] as const) {
      for (const context of [0, 1, 3]) {
        const f: ViewFilter = { mode, context, minor: false };
        const hidden = hiddenRows(rows.length, countedHunks(hunks, false), f);
        check(left, right, rows, hidden);
      }
    }
    // Diffs only: 1 collapsed + change + 1 collapsed + 3 diff rows + 1 collapsed.
    const hidden = hiddenRows(rows.length, hunks, { mode: "diffs", context: 0, minor: false });
    expect(check(left, right, rows, hidden)).toBe(7 * LH);
  });

  it("stays level with wrapped (taller) rows", () => {
    const heights = new Float64Array([20, 60, 40, 20, 20]);
    // Row 1 is a filler on the left; its filler takes the right line's height.
    const rows: Row[] = [[0, 1, 1, 0], [3, 0, 2, 0], [1, 2, 3, 0], [2, 3, 0, 0], [0, 4, 4, 0]];
    expect(check(["a", "b", "c", "d"], ["a", "B", "c", "d"], rows, null, heights)).toBe(160);
  });
});

describe("rowDecorations", () => {
  function analyse(lines: string[], rows: Row[], spans: RowSpans[], side: Side, minor = false) {
    const doc = docOf(lines);
    const lineClasses: string[] = [];
    const marks: string[] = [];
    rowDecorations(doc, rows, spans, side, minor).between(0, doc.length, (from, to, deco: Decoration) => {
      const spec = deco.spec as { class?: string };
      if (from === to && spec.class) lineClasses.push(`${doc.lineAt(from).number}:${spec.class}`);
      else if (spec.class) marks.push(`${doc.sliceString(from, to)}:${spec.class}`);
    });
    return { lineClasses, marks };
  }

  it("marks intra-line spans (UTF-16 offsets) and unimportant rows", () => {
    const rows: Row[] = [[1, 1, 1, 0], [0, 2, 2, 1]];
    const spans: RowSpans[] = [
      { row: 0, left: [[4, 9]], right: [[4, 8]] },
      { row: 1, left: [[0, 5]], right: [[0, 5]] },
    ];
    const left = analyse(["the quick fox", "Hello"], rows, spans, 1);
    expect(left.lineClasses).toEqual(["1:cm-row-changed", "2:cm-row-unimportant"]);
    expect(left.marks).toEqual(["quick:cm-intra", "Hello:cm-intra-minor"]);
    const right = analyse(["the slow fox", "hello"], rows, spans, 2);
    expect(right.marks).toEqual(["slow:cm-intra", "hello:cm-intra-minor"]);
    // Minor on: ignored differences look like real ones.
    const minor = analyse(["the quick fox", "Hello"], rows, spans, 1, true);
    expect(minor.lineClasses).toEqual(["1:cm-row-changed", "2:cm-row-changed"]);
    expect(minor.marks).toEqual(["quick:cm-intra", "Hello:cm-intra"]);
  });

  it("clamps spans that run past the line, and skips rows past the document", () => {
    const { marks } = analyse(["ab"], [[1, 1, 1, 0], [2, 2, 0, 0]], [{ row: 0, left: [[1, 99]] }], 1);
    expect(marks).toEqual(["b:cm-intra"]);
  });
});

describe("lineHeightFor", () => {
  it("rounds to whole pixels", () => {
    expect(lineHeightFor(13)).toBe(20);
    expect(lineHeightFor(16)).toBe(24);
  });
});

describe("changeKinds", () => {
  it("marks each changed line by kind, for both sides", async () => {
    const { changeKinds } = await import("../src/lib/align");
    const rows: [number, number, number, number][] = [
      [0, 1, 1, 0], // same
      [1, 2, 2, 0], // changed
      [2, 3, 0, 0], // left only
      [3, 0, 3, 0], // right only
      [0, 4, 4, 1], // same but unimportant
      [2, 5, 0, 2], // moved
    ];
    expect([...changeKinds(rows, 1)]).toEqual([
      [2, "changed"],
      [3, "removed"],
      [4, "minor"],
      [5, "moved"],
    ]);
    expect([...changeKinds(rows, 2)]).toEqual([
      [2, "changed"],
      [3, "added"],
      [4, "minor"],
    ]);
    // With Minor on, an ignored difference counts as changed.
    expect(changeKinds(rows, 1, true).get(4)).toBe("changed");
  });
});
