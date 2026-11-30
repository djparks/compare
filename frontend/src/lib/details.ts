/** Splits text into plain and highlighted segments by [start, end) UTF-16 spans. */
export function segments(text: string, spans: [number, number][]): { text: string; hl: boolean }[] {
  const out: { text: string; hl: boolean }[] = [];
  let at = 0;
  for (const [s0, e0] of spans) {
    const s = Math.max(at, Math.min(s0, text.length));
    const e = Math.max(s, Math.min(e0, text.length));
    if (s > at) out.push({ text: text.slice(at, s), hl: false });
    if (e > s) out.push({ text: text.slice(s, e), hl: true });
    at = e;
  }
  if (at < text.length || out.length === 0) out.push({ text: text.slice(at), hl: false });
  return out;
}
