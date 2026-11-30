import { describe, expect, it } from "vitest";
import { bindings, COMMANDS, display, eventCombo, Keymap, normalize } from "../src/lib/keymap";

const ev = (key: string, code: string, m: Partial<Record<"metaKey" | "ctrlKey" | "altKey" | "shiftKey", boolean>> = {}) => ({
  key,
  code,
  metaKey: false,
  ctrlKey: false,
  altKey: false,
  shiftKey: false,
  ...m,
});

describe("keymap", () => {
  it("normalizes shortcuts", () => {
    expect(normalize("shift+mod+s", true)).toBe("Mod+Shift+S");
    expect(normalize("Cmd+,", true)).toBe("Mod+,");
    expect(normalize("Ctrl+Tab", true)).toBe("Ctrl+Tab");
    expect(normalize("Ctrl+Tab", false)).toBe("Mod+Tab");
  });

  it("reads key events by physical key", () => {
    // ⌥S types "ß" on a Mac; it's still S.
    expect(eventCombo(ev("ß", "KeyS", { metaKey: true, altKey: true }), true)).toBe("Mod+Alt+S");
    expect(eventCombo(ev("S", "KeyS", { ctrlKey: true, shiftKey: true }), false)).toBe("Mod+Shift+S");
    expect(eventCombo(ev("<", "Comma", { metaKey: true, shiftKey: true }), true)).toBe("Mod+Shift+,");
    expect(eventCombo(ev("F8", "F8"), true)).toBe("F8");
    expect(eventCombo(ev("Shift", "ShiftLeft", { shiftKey: true }), true)).toBe("");
    expect(eventCombo(ev("Tab", "Tab", { ctrlKey: true }), true)).toBe("Ctrl+Tab");
  });

  it("finds commands for the presets and overrides", () => {
    const mac = new Keymap(bindings("default", {}), true);
    expect(mac.command(ev("F8", "F8"))).toBe("diff.next");
    expect(mac.command(ev("ArrowDown", "ArrowDown", { altKey: true }))).toBe("diff.next");
    expect(mac.command(ev("s", "KeyS", { metaKey: true }))).toBe("save");
    expect(mac.command(ev("Tab", "Tab", { ctrlKey: true }))).toBe("tab.next");
    expect(mac.clashes).toEqual([]);
    const win = new Keymap(bindings("default", {}), false);
    expect(win.command(ev("Tab", "Tab", { ctrlKey: true }))).toBe("tab.next");
    expect(win.clashes).toEqual([]);

    const bc = new Keymap(bindings("bc", {}), false);
    expect(bc.command(ev("n", "KeyN", { ctrlKey: true }))).toBe("diff.next");
    expect(bc.command(ev("l", "KeyL", { ctrlKey: true }))).toBe("copy.left");
    expect(bc.command(ev("g", "KeyG", { ctrlKey: true }))).toBe("gotoLine");
    expect(bc.clashes).toEqual([]);

    const custom = new Keymap(bindings("default", { "diff.next": ["Mod+J"], save: [] }), true);
    expect(custom.command(ev("j", "KeyJ", { metaKey: true }))).toBe("diff.next");
    expect(custom.command(ev("F8", "F8"))).toBeNull();
    expect(custom.command(ev("s", "KeyS", { metaKey: true }))).toBeNull();
  });

  it("reports clashes", () => {
    const k = new Keymap(bindings("default", { swap: ["F8"] }), true);
    expect(k.clashes).toEqual([["F8", "diff.next", "swap"]]);
    expect(k.command(ev("F8", "F8"))).toBe("diff.next");
  });

  it("formats shortcuts", () => {
    expect(display("Mod+Shift+S", true)).toBe("⌘⇧S");
    expect(display("Mod+Alt+ArrowRight", false)).toBe("Ctrl+Alt+→");
    expect(display("Ctrl+Tab", true)).toBe("⌃Tab");
  });

  it("has unique command ids", () => {
    expect(new Set(COMMANDS.map((c) => c.id)).size).toBe(COMMANDS.length);
  });
});
