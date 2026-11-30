import { describe, expect, it } from "vitest";
import { filterTableRows, tableSummary } from "../src/lib/tablegrid";
import type { TableRow } from "../src/lib/types";

const rows: TableRow[] = [
  { kind: 0, left: 0, right: 0 },
  { kind: 1, left: 1, right: 1, diff: [2] },
  { kind: 2, left: 2, right: -1 },
  { kind: 3, left: -1, right: 2 },
];

describe("table grid", () => {
  it("filters rows", () => {
    expect(filterTableRows(rows, "all")).toEqual([0, 1, 2, 3]);
    expect(filterTableRows(rows, "diffs")).toEqual([1, 2, 3]);
    expect(filterTableRows(rows, "same")).toEqual([0]);
    expect(filterTableRows(rows, "orphans")).toEqual([2, 3]);
  });
  it("summarizes", () => {
    expect(tableSummary(rows)).toBe("1 changed, 1 left only, 1 right only · 1 same");
    expect(tableSummary([rows[0]!])).toBe("All 1 row the same");
    expect(tableSummary([])).toBe("No rows");
  });
});
