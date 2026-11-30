// Keyboard shortcuts: named commands, two presets and per-command
// overrides (Settings › Keyboard). Pure (no DOM state), so it can be tested.
//
// A shortcut is written as modifiers then a key, joined with "+":
// "Mod+Shift+S", "Alt+ArrowDown", "F8". "Mod" is ⌘ on macOS and Ctrl
// elsewhere; "Ctrl" is the Control key itself (only distinct on macOS).

export type Preset = "default" | "bc";

export interface Command {
  id: string;
  label: string;
  group: string;
  /** Default preset. */
  keys: string[];
  /** Beyond Compare-style preset; missing means the same as default. */
  bc?: string[];
}

export const COMMANDS: Command[] = [
  { id: "diff.next", label: "Next difference", group: "Navigate", keys: ["F8", "Alt+ArrowDown"], bc: ["Mod+N", "F8"] },
  { id: "diff.prev", label: "Previous difference", group: "Navigate", keys: ["F7", "Alt+ArrowUp"], bc: ["Mod+P", "F7"] },
  { id: "diff.first", label: "First difference", group: "Navigate", keys: ["Shift+F7"] },
  { id: "diff.last", label: "Last difference", group: "Navigate", keys: ["Shift+F8"] },
  { id: "gotoLine", label: "Go to line", group: "Navigate", keys: ["Mod+L"], bc: ["Mod+G"] },
  { id: "bookmark.toggle", label: "Toggle bookmark", group: "Navigate", keys: ["Mod+F2"] },
  { id: "bookmark.next", label: "Next bookmark", group: "Navigate", keys: ["F2"] },
  { id: "bookmark.prev", label: "Previous bookmark", group: "Navigate", keys: ["Shift+F2"] },
  { id: "copy.right", label: "Copy to right", group: "Edit", keys: ["Mod+Alt+ArrowRight"], bc: ["Mod+R"] },
  { id: "copy.left", label: "Copy to left", group: "Edit", keys: ["Mod+Alt+ArrowLeft"], bc: ["Mod+L"] },
  { id: "find", label: "Find", group: "Edit", keys: ["Mod+F"] },
  { id: "findNext", label: "Find next", group: "Edit", keys: ["Mod+G", "F3"], bc: ["F3"] },
  { id: "findPrev", label: "Find previous", group: "Edit", keys: ["Mod+Shift+G", "Shift+F3"], bc: ["Shift+F3"] },
  { id: "replace", label: "Replace", group: "Edit", keys: ["Mod+Alt+F"], bc: ["Mod+H"] },
  { id: "save", label: "Save both sides", group: "File", keys: ["Mod+S"] },
  { id: "saveAs", label: "Save this side as…", group: "File", keys: ["Mod+Shift+S"] },
  { id: "reload", label: "Reload / rescan", group: "File", keys: ["F5", "Mod+R"], bc: ["F5"] },
  { id: "swap", label: "Swap sides", group: "File", keys: [] },
  { id: "tab.close", label: "Close tab", group: "Tabs", keys: ["Mod+W"] },
  { id: "tab.next", label: "Next tab", group: "Tabs", keys: ["Ctrl+Tab"] },
  { id: "tab.prev", label: "Previous tab", group: "Tabs", keys: ["Ctrl+Shift+Tab"] },
  { id: "settings", label: "Settings", group: "Tabs", keys: ["Mod+,"] },
  { id: "help.shortcuts", label: "Keyboard shortcuts", group: "Tabs", keys: ["Mod+/"] },
];

/** Keys that aren't commands (fixed; not remappable). */
export const FIXED_KEYS: { keys: string; what: string }[] = [
  { keys: "Esc", what: "Cancel a pending Align With; close a menu, dialog or find panel" },
  { keys: "Shift+F10 / Menu key", what: "Open the context menu at the cursor (text panes, folder tree)" },
  { keys: "↑ ↓ Home End", what: "Folder tree: move; Shift extends the selection" },
  { keys: "← →", what: "Folder tree: collapse / expand" },
  { keys: "Enter", what: "Folder tree: open (compare files, or expand a folder)" },
  { keys: "Del / ⌘⌫", what: "Folder tree: delete on the focused side" },
  { keys: "⌘/Ctrl+A", what: "Folder tree: select all shown" },
  { keys: "⌘/Ctrl+Z, ⇧⌘Z / Ctrl+Y", what: "Text panes: undo, redo (each side has its own history)" },
  { keys: "Tab, ⇧Tab", what: "Text panes: indent, outdent" },
];

/** The shortcut cheat sheet (docs/SHORTCUTS.md), from COMMANDS. */
export function shortcutsMarkdown(): string {
  const one = (k: string) => {
    const m = display(k, true);
    const o = display(k, false);
    return m === o ? m : `${m} / ${o}`;
  };
  const both = (keys: string[]) => (keys.length ? keys.map(one).join(", ") : "—");
  const lines = [
    "# Keyboard shortcuts",
    "",
    "Generated from `frontend/src/lib/keymap.ts`; `frontend/test/docs.test.ts` checks it's current.",
    "Each shortcut is shown as macOS / Windows and Linux. Change any of them in",
    "**Settings › Keyboard**, which also offers a Beyond Compare-style preset.",
    "In the app, ⌘/ (Ctrl+/) shows this list.",
    "",
  ];
  for (const g of [...new Set(COMMANDS.map((c) => c.group))]) {
    lines.push(`## ${g}`, "", "| Command | gocompare | Beyond Compare style |", "|---|---|---|");
    for (const c of COMMANDS.filter((x) => x.group === g)) {
      lines.push(`| ${c.label} | ${both(c.keys)} | ${both(c.bc ?? c.keys)} |`);
    }
    lines.push("");
  }
  lines.push("## Other keys", "", "These are fixed.", "", "| Keys | What they do |", "|---|---|");
  for (const f of FIXED_KEYS) lines.push(`| ${f.keys} | ${f.what} |`);
  return lines.join("\n") + "\n";
}

export const PRESETS: { id: Preset; label: string }[] = [
  { id: "default", label: "gocompare" },
  { id: "bc", label: "Beyond Compare style" },
];

const MODS = ["Mod", "Ctrl", "Alt", "Shift"] as const;

/** Puts modifiers in a fixed order so "Shift+Mod+S" equals "Mod+Shift+S". */
export function normalize(combo: string, mac: boolean): string {
  const parts = combo.split("+").filter(Boolean);
  if (combo.endsWith("++")) parts.push("+");
  const key = parts.pop() ?? "";
  let mods = parts.map((p) => (p.toLowerCase() === "cmd" || p.toLowerCase() === "meta" ? "Mod" : p[0]!.toUpperCase() + p.slice(1).toLowerCase()));
  // Off macOS there is no separate Control: Ctrl is Mod.
  if (!mac) mods = mods.map((m) => (m === "Ctrl" ? "Mod" : m));
  const set = new Set(mods);
  const k = key.length === 1 ? key.toUpperCase() : key;
  return [...MODS.filter((m) => set.has(m)), k].join("+");
}

const CODE_KEYS: Record<string, string> = {
  Comma: ",",
  Period: ".",
  Slash: "/",
  Semicolon: ";",
  Quote: "'",
  BracketLeft: "[",
  BracketRight: "]",
  Backslash: "\\",
  Minus: "-",
  Equal: "=",
  Backquote: "`",
};

/** The shortcut a key event makes, or "" for a lone modifier key. */
export function eventCombo(
  e: Pick<KeyboardEvent, "key" | "code" | "metaKey" | "ctrlKey" | "altKey" | "shiftKey">,
  mac: boolean,
): string {
  if (["Meta", "Control", "Alt", "Shift"].includes(e.key)) return "";
  // Letters, digits and punctuation by physical key, so Alt (which types
  // other characters on macOS) and Shift don't change the name.
  let key = e.key;
  if (/^Key[A-Z]$/.test(e.code)) key = e.code.slice(3);
  else if (/^Digit\d$/.test(e.code)) key = e.code.slice(5);
  else if (CODE_KEYS[e.code]) key = CODE_KEYS[e.code]!;
  else if (key === " ") key = "Space";
  const mods: string[] = [];
  if (mac ? e.metaKey : e.ctrlKey) mods.push("Mod");
  if (mac && e.ctrlKey) mods.push("Ctrl");
  if (e.altKey) mods.push("Alt");
  if (e.shiftKey) mods.push("Shift");
  return normalize([...mods, key].join("+"), mac);
}

/** Each command's shortcuts: the preset's, with overrides applied. */
export function bindings(preset: Preset, custom: Record<string, string[]>): Map<string, string[]> {
  const out = new Map<string, string[]>();
  for (const c of COMMANDS) {
    const base = preset === "bc" && c.bc ? c.bc : c.keys;
    out.set(c.id, custom[c.id] ?? base);
  }
  return out;
}

/** A lookup from shortcut to command. Later commands lose clashes. */
export class Keymap {
  private byCombo = new Map<string, string>();
  readonly clashes: [string, string, string][] = []; // [combo, kept, lost]

  constructor(
    readonly bound: Map<string, string[]>,
    readonly mac: boolean,
  ) {
    for (const [id, combos] of bound) {
      for (const c of combos) {
        const n = normalize(c, mac);
        const prev = this.byCombo.get(n);
        if (prev && prev !== id) this.clashes.push([n, prev, id]);
        else this.byCombo.set(n, id);
      }
    }
  }

  /** The command for a key event, or null. */
  command(e: Parameters<typeof eventCombo>[0]): string | null {
    const c = eventCombo(e, this.mac);
    return c ? (this.byCombo.get(c) ?? null) : null;
  }

  /** The first shortcut of a command, formatted for menus and tooltips. */
  label(id: string): string {
    const c = this.bound.get(id)?.[0];
    return c ? display(c, this.mac) : "";
  }
}

const SYMBOLS: Record<string, string> = {
  ArrowUp: "↑",
  ArrowDown: "↓",
  ArrowLeft: "←",
  ArrowRight: "→",
};

/** A shortcut as people read it: "⌘⇧S" on macOS, "Ctrl+Shift+S" elsewhere. */
export function display(combo: string, mac: boolean): string {
  const parts = normalize(combo, mac).split("+");
  const key = parts.pop()!;
  const k = SYMBOLS[key] ?? key;
  if (mac) {
    const sym: Record<string, string> = { Mod: "⌘", Ctrl: "⌃", Alt: "⌥", Shift: "⇧" };
    return parts.map((p) => sym[p]).join("") + k;
  }
  const word: Record<string, string> = { Mod: "Ctrl", Ctrl: "Ctrl", Alt: "Alt", Shift: "Shift" };
  return [...parts.map((p) => word[p]), k].join("+");
}
