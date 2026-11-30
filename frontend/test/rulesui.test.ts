import { describe, expect, it } from "vitest";
import { guessReplacement, movedPartner } from "../src/lib/rulesui";

describe("guessReplacement", () => {
  it("widens the difference to whole words", () => {
    expect(guessReplacement("call oldName()", "call newName()")).toEqual({ left: "oldName", right: "newName" });
    expect(guessReplacement("x = v1.0", "x = v2.0")).toEqual({ left: "v1", right: "v2" });
    expect(guessReplacement("a.foo.b", "a.barbaz.b")).toEqual({ left: "foo", right: "barbaz" });
    expect(guessReplacement("héllo wörld", "héllo wèrld")).toEqual({ left: "wörld", right: "wèrld" });
  });
  it("gives nothing for equal lines or when one side would be empty", () => {
    expect(guessReplacement("same", "same")).toBeNull();
    expect(guessReplacement("", "x")).toBeNull();
    expect(guessReplacement("f(a)", "f(a) ")).toBeNull();
  });
  it("takes the first differing word when a rename repeats", () => {
    expect(guessReplacement("func oldHelper(x int) int { return oldHelper2(x) }", "func newHelper(x int) int { return newHelper2(x) }")).toEqual({
      left: "oldHelper",
      right: "newHelper",
    });
  });
  it("takes the whole word for an insertion inside it", () => {
    expect(guessReplacement("ab", "a b")).toEqual({ left: "ab", right: "a b" });
  });
});

describe("movedPartner", () => {
  const moves: [number, number, number][] = [[2, 10, 3]];
  it("maps a moved line to its other place", () => {
    expect(movedPartner(moves, 1, 3)).toBe(11);
    expect(movedPartner(moves, 2, 12)).toBe(4);
    expect(movedPartner(moves, 1, 5)).toBe(0);
  });
});
