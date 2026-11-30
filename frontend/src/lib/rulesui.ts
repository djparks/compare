// Pure helpers for the rules UI (replacements, moved blocks), testable
// without the DOM.

const WORD = /[\p{L}\p{N}_$]/u;

/**
 * The text that differs between two lines, widened to whole words: the
 * natural first guess for a replacement. "call oldName()" / "call
 * newName()" gives oldName / newName. Null when the lines are equal or
 * one side is empty.
 */
export function guessReplacement(left: string, right: string): { left: string; right: string } | null {
  if (left === right) return null;
  // Same shape (a rename that may occur several times): the first word
  // that differs. Plain-text matching then covers its other uses too.
  const ta = tokens(left);
  const tb = tokens(right);
  if (ta.length === tb.length) {
    const i = ta.findIndex((t, k) => t !== tb[k]);
    if (i >= 0 && WORD.test(ta[i]![0]!) && WORD.test(tb[i]![0]!)) return { left: ta[i]!, right: tb[i]! };
  }
  const a = [...left];
  const b = [...right];
  let p = 0;
  while (p < a.length && p < b.length && a[p] === b[p]) p++;
  let s = 0;
  while (s < a.length - p && s < b.length - p && a[a.length - 1 - s] === b[b.length - 1 - s]) s++;
  // Widen to word boundaries (both sides share the prefix and suffix).
  while (p > 0 && WORD.test(a[p - 1]!)) p--;
  while (s > 0 && WORD.test(a[a.length - s]!)) s--;
  const l = a.slice(p, a.length - s).join("").trim();
  const r = b.slice(p, b.length - s).join("").trim();
  return l && r ? { left: l, right: r } : null;
}

/** Words (letters, digits, _ and $) and single other characters. */
function tokens(s: string): string[] {
  return s.match(/[\p{L}\p{N}_$]+|[^\p{L}\p{N}_$]/gu) ?? [];
}

/**
 * The lines opposite a moved line: for a 1-based line on one side, the
 * matching line on the other side, or 0 when it isn't part of a move.
 */
export function movedPartner(moves: [number, number, number][], side: 1 | 2, line: number): number {
  for (const [l, r, n] of moves) {
    const [from, to] = side === 1 ? [l, r] : [r, l];
    if (line >= from && line < from + n) return to + (line - from);
  }
  return 0;
}
