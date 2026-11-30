// Layout of the overview map: coloured runs of rows scaled to its height.

import { FLAG_MOVED, FLAG_UNIMPORTANT, KIND, type Hunk, type Row } from "./types";

export type RunKind = "changed" | "left" | "right" | "minor" | "moved";

export interface OverviewRun {
  kind: RunKind;
  y: number;
  h: number;
}

/**
 * Coloured runs for the overview map, scaled to height px. Rows in counted
 * hunks are coloured by kind; other differing rows (ignored differences,
 * with Minor off) are "minor". Every run is at least 2 px so one changed
 * line in a huge file stays visible; adjacent runs of the same kind merge.
 */
export function overviewRuns(rows: Row[], counted: Hunk[], minor: boolean, height: number): OverviewRun[] {
  const n = rows.length;
  const out: OverviewRun[] = [];
  if (n === 0 || height <= 0) return out;
  const scale = height / n;
  const counts = new Uint8Array(n);
  for (const [s, e] of counted) counts.fill(1, s, e);
  const kindOf = (r: Row, i: number): RunKind | null => {
    const differs = r[0] !== KIND.SAME || (r[3] & FLAG_UNIMPORTANT) !== 0;
    if (!differs) return null;
    if (!counts[i] || ((r[3] & FLAG_UNIMPORTANT) !== 0 && !minor)) return "minor";
    if (r[3] & FLAG_MOVED) return "moved";
    if (r[0] === KIND.LEFT_ONLY) return "left";
    if (r[0] === KIND.RIGHT_ONLY) return "right";
    return "changed";
  };
  for (let i = 0; i < n; ) {
    const k = kindOf(rows[i]!, i);
    if (!k) {
      i++;
      continue;
    }
    const s = i;
    while (i < n && kindOf(rows[i]!, i) === k) i++;
    const y = s * scale;
    const h = Math.max(2, (i - s) * scale);
    const prev = out[out.length - 1];
    if (prev && prev.kind === k && y <= prev.y + prev.h + 0.5) prev.h = Math.max(prev.h, y + h - prev.y);
    else out.push({ kind: k, y, h });
  }
  return out;
}
