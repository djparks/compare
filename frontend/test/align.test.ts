import { Text } from "@codemirror/state";
import { describe, expect, it } from "vitest";
import { buildDecorations, FillerWidget, lineHeightFor, type Side } from "../src/lib/align";
import type { Row, RowSpans } from "../src/lib/types";

function analyse(lines: string[], rows: Row[], spans: RowSpans[], side: Side) {
  const doc = Text.of(lines.length ? lines : [""]);
  let filler = 0;
  const lineClasses: string[] = [];
  const marks: string[] = [];
  buildDecorations(doc, lines.length, rows, spans, side, 20).between(0, doc.length, (from, to, deco) => {
    const spec = deco.spec as { block?: boolean; widget?: FillerWidget; class?: string };
    if (spec.block && spec.widget) filler += spec.widget.rows;
    else if (from === to && spec.class) lineClasses.push(`${doc.lineAt(from).number}:${spec.class}`);
    else if (spec.class) marks.push(`${doc.sliceString(from, to)}:${spec.class}`);
  });
  return { visualRows: doc.lines + filler, lineClasses, marks };
}

/** Lines + filler must equal the row count on each side (equal heights). */
function check(left: string[], right: string[], rows: Row[], spans: RowSpans[] = []) {
  for (const [side, lines] of [[1, left], [2, right]] as const) {
    expect(analyse(lines, rows, spans, side).visualRows, `side ${side}`).toBe(Math.max(1, rows.length));
  }
}

describe("buildDecorations", () => {
  it("keeps the Beyond Compare example level", () => {
    check(["Gibberish", "1", "2", "3", "4"], ["Gibberish", "1", "2", "5", "4"],
      [[0, 1, 1, 0], [0, 2, 2, 0], [0, 3, 3, 0], [1, 4, 4, 0], [0, 5, 5, 0]]);
  });

  it("handles the isolated form (left-only then right-only)", () => {
    check(["Gibberish", "1", "2", "3", "4"], ["Gibberish", "1", "2", "5", "4"],
      [[0, 1, 1, 0], [0, 2, 2, 0], [0, 3, 3, 0], [2, 4, 0, 0], [3, 0, 4, 0], [0, 5, 5, 0]]);
  });

  it("places filler at the start and end", () => {
    check(["b"], ["a", "b", "c"], [[3, 0, 1, 0], [0, 1, 2, 0], [3, 0, 3, 0]]);
  });

  it("handles an empty side", () => {
    check([], ["x", "y"], [[3, 0, 1, 0], [3, 0, 2, 0]]);
    check(["x", "y", "z"], [], [[2, 1, 0, 0], [2, 2, 0, 0], [2, 3, 0, 0]]);
  });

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
  });

  it("clamps spans that run past the line", () => {
    const { marks } = analyse(["ab"], [[1, 1, 1, 0]], [{ row: 0, left: [[1, 99]] }], 1);
    expect(marks).toEqual(["b:cm-intra"]);
  });
});

describe("lineHeightFor", () => {
  it("rounds to whole pixels", () => {
    expect(lineHeightFor(13)).toBe(20);
    expect(lineHeightFor(16)).toBe(24);
  });
});
