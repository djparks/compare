import { ChangeSet, Text, type ChangeSpec } from "@codemirror/state";
import { describe, expect, it } from "vitest";
import { ConstraintModel, describeRange, mapRange, type Range } from "../src/lib/constraints";

const doc = (n: number) => Text.of(Array.from({ length: n }, (_, i) => `line ${i + 1}`));

/** Applies spec to d; returns [changes, new doc]. */
function edit(d: Text, spec: ChangeSpec): [ChangeSet, Text] {
  const cs = ChangeSet.of(spec, d.length);
  return [cs, cs.apply(d)];
}
const lineStart = (d: Text, n: number) => d.line(n).from;
const lineEnd = (d: Text, n: number) => d.line(n).to;

describe("newest wins", () => {
  it("a new alignment replaces crossing and overlapping ones", () => {
    const m = new ConstraintModel();
    m.addAnchor([1, 1], [2, 2]);
    expect(m.addAnchor([3, 3], [3, 3])).toBe(0); // compatible
    expect(m.addAnchor([4, 4], [1, 1])).toBe(2); // crosses both
    expect(m.toJSON().anchors).toEqual([{ left: [4, 4], right: [1, 1] }]);
    expect(m.addAnchor([4, 6], [2, 2])).toBe(1); // shares left line 4
    expect(m.anchors).toHaveLength(1);
  });

  it("a new alignment trims isolations on its lines", () => {
    const m = new ConstraintModel();
    m.addIsolation(1, [2, 6]);
    m.addAnchor([4, 4], [4, 4]);
    expect(m.toJSON().isolations).toEqual([
      { side: "left", lines: [2, 3] },
      { side: "left", lines: [5, 6] },
    ]);
  });

  it("a new isolation removes alignments on its lines and merges with neighbours", () => {
    const m = new ConstraintModel();
    m.addAnchor([3, 3], [7, 7]);
    m.addIsolation(2, [1, 2]);
    expect(m.addIsolation(2, [7, 7])).toBe(1);
    expect(m.anchors).toHaveLength(0);
    m.addIsolation(2, [3, 4]); // adjoins 1-2
    expect(m.toJSON().isolations).toEqual([
      { side: "right", lines: [7, 7] },
      { side: "right", lines: [1, 4] },
    ]);
  });

  it("finds, removes and clears", () => {
    const m = new ConstraintModel();
    m.addAnchor([2, 4], [2, 2]);
    m.addIsolation(1, [7, 7]);
    expect(m.anchorAt(1, 3)?.left).toEqual([2, 4]);
    expect(m.anchorAt(2, 3)).toBeUndefined();
    const iso = m.isolationAt(1, 7)!;
    m.remove(iso.id);
    expect(m.isolations).toHaveLength(0);
    m.clear();
    expect(m.empty).toBe(true);
  });

  it("round-trips through JSON in creation order", () => {
    const m = new ConstraintModel();
    m.addIsolation(2, [9, 9]);
    m.addAnchor([1, 1], [1, 1]);
    const n = new ConstraintModel();
    n.load(m.toJSON());
    expect(n.toJSON()).toEqual(m.toJSON());
  });
});

describe("mapRange (constraints follow their lines)", () => {
  const d = doc(6);
  const cases: [string, ChangeSpec, Range, Range | null][] = [
    ["line inserted above", { from: lineStart(d, 2), insert: "new\n" }, [4, 4], [5, 5]],
    ["typing at the start of the line", { from: lineStart(d, 4), insert: "xx" }, [4, 4], [4, 4]],
    ["line text cleared", { from: lineStart(d, 4), to: lineEnd(d, 4) }, [4, 4], [4, 4]],
    ["line deleted with its newline", { from: lineStart(d, 4), to: lineStart(d, 5) }, [4, 4], null],
    ["last line deleted with the newline before", { from: lineEnd(d, 5), to: lineEnd(d, 6) }, [6, 6], null],
    ["lines above deleted", { from: lineStart(d, 1), to: lineStart(d, 3) }, [4, 4], [2, 2]],
    ["block shrinks when one of its lines goes", { from: lineStart(d, 3), to: lineStart(d, 4) }, [2, 4], [2, 3]],
    ["block grows with a line inserted inside", { from: lineStart(d, 3), insert: "new\n" }, [2, 4], [2, 5]],
    ["whole block deleted", { from: lineStart(d, 2), to: lineStart(d, 5) }, [2, 4], null],
    ["line replaced by other text (copy)", { from: lineStart(d, 3), to: lineStart(d, 4), insert: "other\n" }, [3, 3], null],
  ];
  for (const [name, spec, r, want] of cases) {
    it(name, () => {
      const [cs, nd] = edit(d, spec);
      expect(mapRange(r, cs, d, nd)).toEqual(want);
    });
  }

  it("drops constraints whose line is deleted, per side", () => {
    const m = new ConstraintModel();
    m.addAnchor([2, 2], [2, 2]);
    m.addIsolation(1, [5, 5]);
    m.addIsolation(2, [5, 5]);
    const [cs, nd] = edit(d, { from: lineStart(d, 5), to: lineStart(d, 6) });
    expect(m.mapSide(1, cs, d, nd)).toBe(1);
    expect(m.toJSON()).toEqual({
      anchors: [{ left: [2, 2], right: [2, 2] }],
      isolations: [{ side: "right", lines: [5, 5] }],
    });
  });
});

describe("markers", () => {
  it("marks block positions per side", () => {
    const m = new ConstraintModel();
    m.addAnchor([2, 4], [6, 6]);
    m.addIsolation(1, [8, 8]);
    expect([...m.markers(1)]).toEqual([
      [2, "mk-anchor mk-first"],
      [3, "mk-anchor mk-mid"],
      [4, "mk-anchor mk-last"],
      [8, "mk-iso mk-single"],
    ]);
    expect([...m.markers(2)]).toEqual([[6, "mk-anchor mk-single"]]);
  });
  it("describes ranges", () => {
    expect(describeRange([3, 3])).toBe("line 3");
    expect(describeRange([3, 5])).toBe("lines 3–5");
  });
});
