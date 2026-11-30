// One CodeMirror pane of a text comparison: the editor, its undo history,
// and the two decoration layers from align.ts, which are mapped through
// edits so highlights stay roughly in place until the re-diff arrives.

import { history, historyKeymap, defaultKeymap, indentLess, indentMore, insertTab, isolateHistory } from "@codemirror/commands";
import { indentUnit } from "@codemirror/language";
import {
  type ChangeSet,
  type ChangeSpec,
  Compartment,
  EditorState,
  type Extension,
  RangeSet,
  StateEffect,
  StateField,
  type Text,
} from "@codemirror/state";
import {
  Decoration,
  type DecorationSet,
  drawSelection,
  EditorView,
  gutter,
  GutterMarker,
  highlightActiveLine,
  highlightWhitespace,
  keymap,
  lineNumbers,
} from "@codemirror/view";
import { findNext, findPrevious, gotoLine, openSearchPanel, search } from "@codemirror/search";
import { KIND_SYMBOL, type ChangeKind } from "./align";
import type { Side } from "./edits";
import type { LangKey } from "./languages";
import { syntaxExtension } from "./syntax";

// Alt+↑/↓ navigate between differences here, so drop CodeMirror's "move
// line" bindings for them.
const editorKeymap = defaultKeymap.filter((b) => b.key !== "Alt-ArrowUp" && b.key !== "Alt-ArrowDown");

export interface PaneConfig {
  readOnly: boolean;
  wrap: boolean;
  whitespace: boolean;
  tabWidth: number;
  /** Syntax highlighting mode (null: plain text). */
  language: LangKey | null;
}

export interface PaneEvents {
  /** The document changed (typing, paste, undo, copy from the other side). */
  docChanged(side: Side, changes: ChangeSet, oldDoc: Text, newDoc: Text): void;
  /** The cursor moved (or the document changed under it). */
  selection(side: Side): void;
  focus(side: Side): void;
  /** Heights, the viewport or scrolling changed: re-measure, redraw overlays. */
  geometry(side: Side): void;
  contextMenu(side: Side, e: MouseEvent, pos: number): void;
}

function decoLayer() {
  const set = StateEffect.define<DecorationSet>();
  const field = StateField.define<DecorationSet>({
    create: () => Decoration.none,
    update(value, tr) {
      value = value.map(tr.changes);
      for (const e of tr.effects) if (e.is(set)) value = e.value;
      return value;
    },
    provide: (f) => EditorView.decorations.from(f),
  });
  return { set, field };
}

/** A gutter marker for an aligned or isolated line; cls names which. */
class ConstraintMarker extends GutterMarker {
  constructor(readonly cls: string) {
    super();
    this.elementClass = cls;
  }
  eq(o: ConstraintMarker): boolean {
    return o.cls === this.cls;
  }
  toDOM(): Node {
    const el = document.createElement("span");
    el.className = "mk " + this.cls;
    return el;
  }
}

const setMarkers = StateEffect.define<RangeSet<GutterMarker>>();
const markerField = StateField.define<RangeSet<GutterMarker>>({
  create: () => RangeSet.empty,
  update(value, tr) {
    value = value.map(tr.changes);
    for (const e of tr.effects) if (e.is(setMarkers)) value = e.value;
    return value;
  },
});
/** Bookmarks: gutter markers that move with their lines as text is edited. */
class BookmarkMarker extends GutterMarker {
  elementClass = "has-bookmark";
  eq(): boolean {
    return true;
  }
  toDOM(): Node {
    const el = document.createElement("span");
    el.className = "bm";
    el.title = "Bookmark";
    return el;
  }
}
const bookmark = new BookmarkMarker();
const setBookmarks = StateEffect.define<RangeSet<GutterMarker>>();
const bookmarkField = StateField.define<RangeSet<GutterMarker>>({
  create: () => RangeSet.empty,
  update(value, tr) {
    value = value.map(tr.changes);
    for (const e of tr.effects) if (e.is(setBookmarks)) value = e.value;
    return value;
  },
});
const bookmarkGutter = gutter({
  class: "cm-bookmark-gutter",
  markers: (v) => v.state.field(bookmarkField),
});

/** The change-kind gutter (a symbol per changed line; see align.changeKinds). */
class KindMarker extends GutterMarker {
  constructor(readonly kind: ChangeKind) {
    super();
  }
  eq(o: KindMarker): boolean {
    return o.kind === this.kind;
  }
  toDOM(): Node {
    const el = document.createElement("span");
    el.className = "k-" + this.kind;
    el.textContent = KIND_SYMBOL[this.kind];
    el.setAttribute("aria-label", this.kind);
    return el;
  }
}
const kindMarkers = Object.fromEntries(
  (Object.keys(KIND_SYMBOL) as ChangeKind[]).map((k) => [k, new KindMarker(k)]),
) as Record<ChangeKind, KindMarker>;
const setKinds = StateEffect.define<RangeSet<GutterMarker>>();
const kindField = StateField.define<RangeSet<GutterMarker>>({
  create: () => RangeSet.empty,
  update(value, tr) {
    value = value.map(tr.changes);
    for (const e of tr.effects) if (e.is(setKinds)) value = e.value;
    return value;
  },
});
const kindGutter = gutter({
  class: "cm-kind-gutter",
  markers: (v) => v.state.field(kindField),
});

const constraintGutter = gutter({
  class: "cm-constraint-gutter",
  markers: (v) => v.state.field(markerField),
  initialSpacer: () => new ConstraintMarker("mk-spacer"),
});

/** Indent unit for a file: a tab if any line starts with one, else spaces. */
export function indentFor(lines: string[], tabWidth: number): string {
  return lines.some((l) => l.startsWith("\t")) ? "\t" : " ".repeat(tabWidth);
}

export class Pane {
  readonly view: EditorView;
  /** Bumped on every document change, so stale diffs can be recognised. */
  version = 0;
  private readonly rowsLayer = decoLayer();
  private readonly layoutLayer = decoLayer();
  private readonly comp = {
    readOnly: new Compartment(),
    wrap: new Compartment(),
    whitespace: new Compartment(),
    tab: new Compartment(),
    lang: new Compartment(),
  };
  private indent = "    ";

  constructor(
    parent: HTMLElement,
    readonly side: Side,
    private readonly events: PaneEvents,
    lines: string[],
    config: PaneConfig,
  ) {
    this.view = new EditorView({ parent, state: this.state(lines, config) });
    this.view.scrollDOM.addEventListener("scroll", () => this.events.geometry(this.side), { passive: true });
  }

  private configExt(c: PaneConfig) {
    return {
      readOnly: EditorState.readOnly.of(c.readOnly),
      wrap: c.wrap ? EditorView.lineWrapping : [],
      whitespace: c.whitespace ? highlightWhitespace() : [],
      tab: [EditorState.tabSize.of(c.tabWidth), indentUnit.of(this.indent)],
      lang: syntaxExtension(c.language),
    };
  }

  private state(lines: string[], config: PaneConfig): EditorState {
    this.indent = indentFor(lines, config.tabWidth);
    const c = this.configExt(config);
    const side = this.side;
    const ext: Extension[] = [
      markerField,
      bookmarkField,
      bookmarkGutter,
      kindField,
      constraintGutter,
      lineNumbers(),
      kindGutter,
      history(),
      drawSelection(),
      highlightActiveLine(),
      keymap.of([{ key: "Tab", run: insertTab, shift: indentLess }, ...historyKeymap, ...editorKeymap]),
      this.comp.readOnly.of(c.readOnly),
      this.comp.wrap.of(c.wrap),
      this.comp.whitespace.of(c.whitespace),
      this.comp.tab.of(c.tab),
      this.comp.lang.of(c.lang),
      search({ top: true }),
      this.rowsLayer.field,
      this.layoutLayer.field,
      EditorView.scrollHandler.of((view, range) => this.scrollToHidden(view, range.head)),
      EditorView.updateListener.of((u) => {
        if (u.docChanged) {
          this.version++;
          this.events.docChanged(side, u.changes, u.startState.doc, u.state.doc);
        }
        if (u.selectionSet || u.docChanged) this.events.selection(side);
        if (u.focusChanged && u.view.hasFocus) this.events.focus(side);
        if (u.geometryChanged || u.viewportChanged || u.heightChanged) this.events.geometry(side);
      }),
      EditorView.domEventHandlers({
        contextmenu: (e, view) => {
          // From the keyboard (Menu key), open it at the cursor.
          if (e.button !== 2) {
            e.preventDefault();
            this.menuAtCursor();
            return true;
          }
          const pos = view.posAtCoords({ x: e.clientX, y: e.clientY });
          if (pos === null) return false;
          e.preventDefault();
          this.events.contextMenu(side, e, pos);
          return true;
        },
        keydown: (e) => {
          if (e.key === "ContextMenu" || (e.shiftKey && e.key === "F10")) {
            e.preventDefault();
            this.menuAtCursor();
            return true;
          }
          return false;
        },
      }),
    ];
    return EditorState.create({ doc: lines.join("\n"), extensions: ext });
  }

  /**
   * Scrolling the cursor into view when it is inside a section a view filter
   * hides (say, after undoing an edit there): CodeMirror would compute an x
   * position inside the collapsed block and jump far sideways. Instead,
   * bring the collapsed bar into view vertically and leave x alone.
   */
  private scrollToHidden(view: EditorView, head: number): boolean {
    let hidden: { from: number } | null = null;
    view.state.field(this.layoutLayer.field).between(head, head, (from, to, deco) => {
      if ((deco.spec as { block?: boolean }).block && to > from && from <= head && head <= to) {
        hidden = { from };
        return false;
      }
      return undefined;
    });
    if (!hidden) return false;
    const block = view.lineBlockAt((hidden as { from: number }).from);
    const sc = view.scrollDOM;
    const top = block.top + view.documentPadding.top;
    if (top < sc.scrollTop || top + block.height > sc.scrollTop + sc.clientHeight) {
      sc.scrollTop = Math.max(0, top - sc.clientHeight / 3);
    }
    return true;
  }

  /** Opens the context menu at the cursor (keyboard access). */
  private menuAtCursor() {
    const head = this.view.state.selection.main.head;
    const c = this.view.coordsAtPos(head) ?? this.view.contentDOM.getBoundingClientRect();
    const e = new MouseEvent("contextmenu", { clientX: c.left, clientY: c.bottom, button: 2 });
    this.events.contextMenu(this.side, e, head);
  }

  /** Replaces the document (a load or reload): a fresh undo history. */
  setDoc(lines: string[], config: PaneConfig) {
    const top = this.view.scrollDOM.scrollTop;
    const left = this.view.scrollDOM.scrollLeft;
    this.view.setState(this.state(lines, config));
    this.version++;
    this.view.scrollDOM.scrollTop = top;
    this.view.scrollDOM.scrollLeft = left;
  }

  configure(config: PaneConfig) {
    const c = this.configExt(config);
    this.view.dispatch({
      effects: [
        this.comp.readOnly.reconfigure(c.readOnly),
        this.comp.wrap.reconfigure(c.wrap),
        this.comp.whitespace.reconfigure(c.whitespace),
        this.comp.tab.reconfigure(c.tab),
        this.comp.lang.reconfigure(c.lang),
      ],
    });
  }

  /** Shows gutter markers: 1-based line → marker classes. */
  setMarkers(markers: Map<number, string>) {
    const doc = this.view.state.doc;
    const ranges = [...markers]
      .filter(([n]) => n >= 1 && n <= doc.lines)
      .sort((a, b) => a[0] - b[0])
      .map(([n, cls]) => new ConstraintMarker(cls).range(doc.line(n).from));
    this.view.dispatch({ effects: setMarkers.of(RangeSet.of(ranges)) });
  }

  // --- find, go to line ------------------------------------------------

  /** Opens the find panel (focused on the replace field with replace). */
  openSearch(replace = false) {
    openSearchPanel(this.view);
    if (replace) {
      requestAnimationFrame(() => this.view.dom.querySelector<HTMLInputElement>(".cm-search input[name=replace]")?.focus());
    }
  }
  findNext() {
    findNext(this.view);
  }
  findPrevious() {
    findPrevious(this.view);
  }
  gotoLine() {
    gotoLine(this.view);
  }

  // --- bookmarks ----------------------------------------------------------

  /** Bookmarked lines, 1-based, in order. */
  bookmarks(): number[] {
    const out: number[] = [];
    const doc = this.view.state.doc;
    const it = this.view.state.field(bookmarkField).iter();
    for (; it.value; it.next()) {
      const n = doc.lineAt(it.from).number;
      if (out[out.length - 1] !== n) out.push(n);
    }
    return out;
  }

  setBookmarks(lines: number[]) {
    const doc = this.view.state.doc;
    const ranges = [...new Set(lines)]
      .filter((n) => n >= 1 && n <= doc.lines)
      .sort((a, b) => a - b)
      .map((n) => bookmark.range(doc.line(n).from));
    this.view.dispatch({ effects: setBookmarks.of(RangeSet.of(ranges)) });
  }

  /** Adds or removes a bookmark on a 1-based line. */
  toggleBookmark(line: number) {
    const marks = this.bookmarks();
    this.setBookmarks(marks.includes(line) ? marks.filter((n) => n !== line) : [...marks, line]);
  }

  /** Shows the change-kind gutter: 1-based line → kind. */
  setChangeKinds(kinds: Map<number, ChangeKind>) {
    const doc = this.view.state.doc;
    const ranges = [...kinds]
      .filter(([n]) => n >= 1 && n <= doc.lines)
      .sort((a, b) => a[0] - b[0])
      .map(([n, k]) => kindMarkers[k].range(doc.line(n).from));
    this.view.dispatch({ effects: setKinds.of(RangeSet.of(ranges)) });
  }

  setRowDecorations(set: DecorationSet) {
    this.view.dispatch({ effects: this.rowsLayer.set.of(set) });
  }

  setLayoutDecorations(set: DecorationSet) {
    this.view.dispatch({ effects: this.layoutLayer.set.of(set) });
  }

  get readOnly(): boolean {
    return this.view.state.readOnly;
  }

  /** Applies a change as one undo step of its own (copy, paste-replace). */
  apply(change: ChangeSpec, userEvent = "input.copy") {
    this.view.dispatch({ changes: change, userEvent, annotations: isolateHistory.of("full") });
  }

  /** The 1-based line under the cursor. */
  cursorLine(): number {
    const st = this.view.state;
    return st.doc.lineAt(st.selection.main.head).number;
  }

  /** Puts the cursor at the start of a 1-based line, without scrolling. */
  setCursorLine(num: number) {
    const doc = this.view.state.doc;
    if (num < 1 || num > doc.lines) return;
    this.view.dispatch({ selection: { anchor: doc.line(num).from } });
  }

  indentMore() {
    if (!this.readOnly) indentMore(this.view);
  }
  indentLess() {
    if (!this.readOnly) indentLess(this.view);
  }

  selectedText(): string {
    const st = this.view.state;
    return st.selection.ranges.map((r) => st.sliceDoc(r.from, r.to)).join("\n");
  }

  /** Replaces the selection (paste). */
  insert(text: string) {
    if (this.readOnly) return;
    this.view.dispatch(this.view.state.replaceSelection(text), { userEvent: "input.paste" });
  }

  text(): string {
    return this.view.state.doc.toString();
  }

  destroy() {
    this.view.destroy();
  }
}
