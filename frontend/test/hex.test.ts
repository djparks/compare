import { describe, expect, it } from "vitest";
import { hexByte, hexOffset, printable, rangeIndexAt } from "../src/lib/hex";

describe("hex", () => {
  it("formats", () => {
    expect(hexByte(0)).toBe("00");
    expect(hexByte(255)).toBe("ff");
    expect(hexOffset(0x1a2)).toBe("000001a2");
    expect(printable(0x41)).toBe("A");
    expect(printable(0x0a)).toBe(".");
    expect(printable(0x7f)).toBe(".");
  });
  it("finds the range at or after an offset", () => {
    const r: [number, number][] = [
      [2, 4],
      [10, 12],
    ];
    expect(rangeIndexAt(r, 0)).toBe(0);
    expect(rangeIndexAt(r, 3)).toBe(0);
    expect(rangeIndexAt(r, 4)).toBe(1);
    expect(rangeIndexAt(r, 12)).toBe(2);
  });
});
