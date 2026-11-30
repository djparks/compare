import { ChangeSet, Text, type ChangeSpec } from "@codemirror/state";
import { describe, expect, it } from "vitest";
import { copyAll, copyAllRows, copyRows, lineCount, minimalChange, replaceLines, sideRange } from "../src/lib/edits";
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

describe("copyAllRows", () => {
  it("makes the destination equal to the source, hunk by hunk", () => {
    const L = ["a", "b", "c", "d"];
    const R = ["a", "B", "x", "d"];
    const rows: Row[] = [
      [0, 1, 1, 0],
      [1, 2, 2, 0],
      [2, 3, 0, 0],
      [3, 0, 3, 0],
      [0, 4, 4, 0],
    ];
    const hunks: [number, number, number][] = [[1, 4, 0]];
    const ch = copyAllRows(rows, hunks, 1, doc(L), doc(R));
    expect(lines(ChangeSet.of(ch, doc(R).length).apply(doc(R)))).toEqual(L);
    const back = copyAllRows(rows, hunks, 2, doc(R), doc(L));
    expect(lines(ChangeSet.of(back, doc(L).length).apply(doc(L)))).toEqual(R);
  });

  it("handles several hunks, including at both ends", () => {
    // left: X a b Y c     right: a B b c Z
    const L = ["X", "a", "b", "Y", "c"];
    const R = ["a", "B", "b", "c", "Z"];
    const rows: Row[] = [
      [2, 1, 0, 0],
      [0, 2, 1, 0],
      [3, 0, 2, 0],
      [0, 3, 3, 0],
      [2, 4, 0, 0],
      [0, 5, 4, 0],
      [3, 0, 5, 0],
    ];
    const hunks: [number, number, number][] = [[0, 1, 0], [2, 3, 0], [4, 5, 0], [6, 7, 0]];
    for (const [from, src, dst] of [[1, L, R], [2, R, L]] as const) {
      const ch = copyAllRows(rows, hunks, from, doc([...src]), doc([...dst]));
      expect(lines(ChangeSet.of(ch, doc([...dst]).length).apply(doc([...dst])))).toEqual(src);
    }
  });
});

describe("copyAll", () => {
  it("replaces the whole document", () => {
    expect(apply(doc(["x"]), copyAll(doc(["a", "b"]), doc(["x"]))).toString()).toBe("a\nb");
    expect(copyAll(doc(["a"]), doc(["a"]))).toBeNull();
  });
});

describe("minimalChange", () => {
  const applyStr = (a: string, ch: ChangeSpec | null) => apply(Text.of(a.split("\n")), ch).toString();
  it("changes only the differing middle", () => {
    expect(minimalChange("abcXdef", "abcYYdef")).toEqual({ from: 3, to: 4, insert: "YY" });
    expect(minimalChange("same", "same")).toBeNull();
    expect(minimalChange("", "new")).toEqual({ from: 0, to: 0, insert: "new" });
    expect(minimalChange("aaa", "aa")).toEqual({ from: 2, to: 3, insert: "" });
  });
  it("round-trips random edits and never splits an emoji", () => {
    const pieces = ["a", "b", "\n", "😀", "😁", "é"];
    let seed = 7;
    const rnd = (n: number) => ((seed = (seed * 1103515245 + 12345) & 0x7fffffff), seed % n);
    const word = () => Array.from({ length: rnd(8) }, () => pieces[rnd(pieces.length)]).join("");
    for (let i = 0; i < 500; i++) {
      const a = word();
      const b = word();
      const ch = minimalChange(a, b) as { from: number; to: number; insert: string } | null;
      expect(applyStr(a, ch)).toBe(b);
      if (ch) {
        for (const at of [ch.from, ch.to]) expect((a.charCodeAt(at) & 0xfc00) === 0xdc00 && at > 0 && at < a.length).toBe(false);
      }
    }
  });
});
