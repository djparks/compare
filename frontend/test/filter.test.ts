import { describe, expect, it } from "vitest";
import { segments } from "../src/lib/details";
import { countedHunks, firstHunkFrom, hiddenRows, hiddenRuns, hunkAt, nextHunk, prevHunk } from "../src/lib/filter";
import { overviewRuns } from "../src/lib/overview";
import type { Hunk, Row } from "../src/lib/types";

const hunks: Hunk[] = [
  [2, 4, 0],
  [6, 7, 1], // ignored
  [9, 10, 0],
];

describe("filters", () => {
  it("counts ignored hunks only with Minor on", () => {
    expect(countedHunks(hunks, false)).toEqual([hunks[0], hunks[2]]);
    expect(countedHunks(hunks, true)).toEqual(hunks);
  });

  const runs = (mode: "all" | "diffs" | "same" | "context", context = 0, minor = false) =>
    hiddenRuns(hiddenRows(12, countedHunks(hunks, minor), { mode, context, minor }));

  it("hides rows by mode", () => {
    expect(runs("all")).toEqual([]);
    expect(runs("diffs")).toEqual([[0, 2], [4, 9], [10, 12]]);
    expect(runs("diffs", 0, true)).toEqual([[0, 2], [4, 6], [7, 9], [10, 12]]);
    expect(runs("same")).toEqual([[2, 4], [9, 10]]);
    expect(runs("context", 1)).toEqual([[0, 1], [5, 8], [11, 12]]);
    expect(runs("context", 5)).toEqual([]);
  });

  it("returns null when nothing is hidden", () => {
    expect(hiddenRows(0, [], { mode: "diffs", context: 0, minor: false })).toBeNull();
    expect(hiddenRows(3, [], { mode: "same", context: 0, minor: false })).toBeNull();
  });
});

describe("navigation", () => {
  const h = countedHunks(hunks, false); // [2,4) [9,10)
  it("finds hunks around a row", () => {
    expect(hunkAt(h, 3)).toBe(0);
    expect(hunkAt(h, 5)).toBe(-1);
    expect(nextHunk(h, -1)).toBe(0);
    expect(nextHunk(h, 2)).toBe(1); // from inside hunk 0
    expect(nextHunk(h, 9)).toBe(-1);
    expect(prevHunk(h, 9)).toBe(0); // from inside hunk 1
    expect(prevHunk(h, 3)).toBe(-1);
    expect(prevHunk(h, 11)).toBe(1);
  });
  it("finds the first hunk overlapping a row range", () => {
    expect(firstHunkFrom(hunks, 0)).toBe(0);
    expect(firstHunkFrom(hunks, 3)).toBe(0);
    expect(firstHunkFrom(hunks, 4)).toBe(1);
    expect(firstHunkFrom(hunks, 11)).toBe(3);
  });
});

describe("overviewRuns", () => {
  it("colours and merges runs, with a 2 px minimum", () => {
    const rows: Row[] = [
      [0, 1, 1, 0],
      [1, 2, 2, 0],
      [2, 3, 0, 0],
      [3, 0, 3, 0],
      [0, 4, 4, 1], // ignored
    ];
    const counted: Hunk[] = [[1, 4, 0]];
    expect(overviewRuns(rows, counted, false, 100)).toEqual([
      { kind: "changed", y: 20, h: 20 },
      { kind: "left", y: 40, h: 20 },
      { kind: "right", y: 60, h: 20 },
      { kind: "minor", y: 80, h: 20 },
    ]);
    const big = overviewRuns([[1, 1, 1, 0], ...Array.from({ length: 999 }, (): Row => [0, 1, 1, 0])], [[0, 1, 0]], false, 100);
    expect(big).toEqual([{ kind: "changed", y: 0, h: 2 }]);
  });
});

describe("segments", () => {
  it("splits text by spans", () => {
    expect(segments("colour", [[4, 5]])).toEqual([
      { text: "colo", hl: false },
      { text: "u", hl: true },
      { text: "r", hl: false },
    ]);
    expect(segments("", [])).toEqual([{ text: "", hl: false }]);
    expect(segments("ab", [[1, 9]])).toEqual([
      { text: "a", hl: false },
      { text: "b", hl: true },
    ]);
  });
});
