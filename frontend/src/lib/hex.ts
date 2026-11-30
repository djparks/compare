// Formatting and lookup for the hex view.

const HEX = "0123456789abcdef";

export function hexByte(b: number): string {
  return HEX[b >> 4]! + HEX[b & 15]!;
}

/** An offset as at least 8 hex digits. */
export function hexOffset(n: number): string {
  return n.toString(16).padStart(8, "0");
}

/** The byte as a character, or "." when it isn't printable ASCII. */
export function printable(b: number): string {
  return b >= 0x20 && b < 0x7f ? String.fromCharCode(b) : ".";
}

/** Index of the first range ending after off (ranges sorted, [start, end)). */
export function rangeIndexAt(ranges: [number, number][], off: number): number {
  let lo = 0;
  let hi = ranges.length;
  while (lo < hi) {
    const mid = (lo + hi) >> 1;
    if (ranges[mid]![1] <= off) lo = mid + 1;
    else hi = mid;
  }
  return lo;
}
