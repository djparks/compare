// Pure helpers for the table compare view.

import type { TableRow } from "./types";

export type TableFilter = "all" | "diffs" | "same" | "orphans";

export const TABLE_FILTERS: { mode: TableFilter; label: string; title: string }[] = [
  { mode: "all", label: "All", title: "Show every row" },
  { mode: "diffs", label: "Diffs", title: "Show changed rows and rows on one side only" },
  { mode: "same", label: "Same", title: "Show rows that are the same" },
  { mode: "orphans", label: "Orphans", title: "Show rows on one side only" },
];

/** Indexes of the rows a filter shows. */
export function filterTableRows(rows: TableRow[], f: TableFilter): number[] {
  const out: number[] = [];
  rows.forEach((r, i) => {
    const show =
      f === "all" ||
      (f === "diffs" && r.kind !== 0) ||
      (f === "same" && r.kind === 0) ||
      (f === "orphans" && (r.kind === 2 || r.kind === 3));
    if (show) out.push(i);
  });
  return out;
}

/** Counts of rows by kind: [same, changed, left only, right only]. */
export function tableCounts(rows: TableRow[]): [number, number, number, number] {
  const c: [number, number, number, number] = [0, 0, 0, 0];
  for (const r of rows) c[r.kind]++;
  return c;
}

/** "3 changed, 1 left only · 12 same", or "All 12 rows the same". */
export function tableSummary(rows: TableRow[]): string {
  const [same, changed, lo, ro] = tableCounts(rows);
  const parts: string[] = [];
  if (changed) parts.push(`${changed} changed`);
  if (lo) parts.push(`${lo} left only`);
  if (ro) parts.push(`${ro} right only`);
  if (!parts.length) return same ? `All ${same} ${same === 1 ? "row" : "rows"} the same` : "No rows";
  return `${parts.join(", ")} · ${same} same`;
}
