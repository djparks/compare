import { ChangeSet, Text, type ChangeSpec } from "@codemirror/state";
import { describe, expect, it } from "vitest";
import { copyAll, copyRows, lineCount, replaceLines, sideRange } from "../src/lib/edits";
import type { Row } from "../src/lib/types";

const doc = (lines: string[]) => Text.of(lines.length ? lines : [""]);
const lines = (d: Text) => (lineCount(d) === 0 ? [] : d.toString().split("\n"));
function apply(d: Text, ch: ChangeSpec | null): Text {
  return ch ? ChangeSet.of(ch, d.length).apply(d) : d;
}

describe("replaceLines", () => {
  // Every [a, b) range of a few documents, with 0–2 replacement lines,
  // checked against plain array splicing.
  it("matches array splice for all ranges", () => {
    for (const base of [[], ["a"], ["a", "b"], ["a", "b", "c"], ["", ""]]) {
      for (let a = 0; a <= base.length; a++) {
        for (let b = a; b <= base.length; b++) {
          for (const ins of [[], ["X"], ["X", "Y"], [""]]) {
            const want = [...base];
            want.splice(a, b - a, ...ins);
            const got = lines(apply(doc(base), replaceLines(doc(base), a, b, ins)));
            // A document of one empty line reads back as no lines; the two
            // are the same document text.
            const norm = (l: string[]) => (l.length === 1 && l[0] === "" ? [] : l);
            expect(norm(got), `${JSON.stringify(base)} [${a},${b}) ← ${JSON.stringify(ins)}`).toEqual(norm(want));
          }
        }
      }
    }
  });

  it("returns null for no-ops and rejects bad ranges", () => {
    expect(replaceLines(doc(["a"]), 0, 1, ["a"])).toBeNull();
    expect(replaceLines(doc(["a"]), 1, 1, [])).toBeNull();
    expect(() => replaceLines(doc(["a"]), 0, 2, [])).toThrow(RangeError);
  });
});

describe("copyRows", () => {
  // Left: a b c d     Right: a B x d
  // rows: same, changed(b/B), right-only(x)... built by hand:
  const L = ["a", "b", "c", "d"];
  const R = ["a", "B", "x", "d"];
  const rows: Row[] = [
    [0, 1, 1, 0],
    [1, 2, 2, 0],
    [2, 3, 0, 0],
    [3, 0, 3, 0],
    [0, 4, 4, 0],
  ];

  it("copies a section to the right", () => {
    const got = apply(doc(R), copyRows(rows, 1, 4, 1, doc(L), doc(R)));
    expect(lines(got)).toEqual(L);
  });

  it("copies a section to the left", () => {
    const got = apply(doc(L), copyRows(rows, 1, 4, 2, doc(R), doc(L)));
    expect(lines(got)).toEqual(R);
  });

  it("copies one line, inserting opposite a filler", () => {
    // Row 2 is left-only: copying it right inserts "c" after "B".
    const got = apply(doc(R), copyRows(rows, 2, 3, 1, doc(L), doc(R)));
    expect(lines(got)).toEqual(["a", "B", "c", "x", "d"]);
    // Copying a filler (left side of row 3) deletes the right's line.
    const del = apply(doc(R), copyRows(rows, 3, 4, 1, doc(L), doc(R)));
    expect(lines(del)).toEqual(["a", "B", "d"]);
  });

  it("finds the insertion point before the first row", () => {
    expect(sideRange([[3, 0, 1, 0], [0, 1, 2, 0]], 1, 0, 1)).toEqual([0, 0]);
    expect(sideRange(rows, 2, 2, 3)).toEqual([2, 2]);
  });

  it("copies into an empty side", () => {
    const r: Row[] = [[2, 1, 0, 0], [2, 2, 0, 0]];
    expect(lines(apply(doc([]), copyRows(r, 0, 2, 1, doc(["p", "q"]), doc([]))))).toEqual(["p", "q"]);
  });
});

describe("copyAll", () => {
  it("replaces the whole document", () => {
    expect(apply(doc(["x"]), copyAll(doc(["a", "b"]), doc(["x"]))).toString()).toBe("a\nb");
    expect(copyAll(doc(["a"]), doc(["a"]))).toBeNull();
  });
});
