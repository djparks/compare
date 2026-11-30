// The two panes of a text comparison and everything that spans both:
// alignment layout, view filters, word-wrap height matching, synced
// scrolling, navigation and copying between sides. The Svelte component
// owns the data flow (loading, re-diffing, saving); this owns the editors.

import { ConstraintModel, type Range } from "./constraints";
import { changeKinds, layoutDecorations, RowHeights, rowDecorations, sideLayout, type SideLayout } from "./align";
import { copyAll, copyAllRows, copyRows, lineCount, minimalChange, other, type Side } from "./edits";
import { countedHunks, hiddenRows, hunkAt, type ViewFilter } from "./filter";
import { docTop, PaneGeometry } from "./geometry";
import { Pane, type PaneConfig, type PaneEvents } from "./pane";
import { samePosition, setScroll, syncScroll, type ScrollMap } from "./scrollsync";
import type { LangKey } from "./languages";
import type { ConstraintSet, DiffData, Hunk, Row, RowSpans } from "./types";

export interface ViewConfig {
  lineHeight: number;
  wrap: boolean;
  whitespace: boolean;
  tabWidth: number;
  readOnly: [boolean, boolean];
  /** Each side's syntax highlighting mode (null: plain text). */
  languages: [LangKey | null, LangKey | null];
}

export interface TextPanesEvents {
  /** A side's document changed; schedule a re-diff. */
  edited(side: Side): void;
  /** The cursor moved to a row (-1: unknown) in a side. */
  cursor(side: Side, row: number): void;
  focus(side: Side): void;
  /** Scrolling or layout changed: redraw overlays (strip, overview). */
  viewport(): void;
  contextMenu(side: Side, e: MouseEvent, row: number, target: MenuTarget): void;
  /** Something to tell the user (e.g. constraints dropped by an edit). */
  notice(text: string): void;
  /** Alignments, isolations or the pending Align With changed. */
  constraints(): void;
}

/** What a right-click is on. */
export interface MenuTarget {
  /** The clicked 1-based line. */
  line: number;
  /** The selected lines if the click is inside a selection, else just the line. */
  lines: Range;
  /** The click was on a filler or collapsed bar, not a line. */
  onGap: boolean;
  /** The document is empty: its one line isn't a real line. */
  empty: boolean;
}

/** The first half of an Align With: lines picked on one side. */
export interface PendingAlign {
  side: Side;
  lines: Range;
}

const SIDES = [1, 2] as const;

export class TextPanes {
  readonly panes: [Pane, Pane];
  rows: Row[] = [];
  private spans: RowSpans[] = [];
  hunks: Hunk[] = [];
  /** Hunks that count as differences under the current Minor setting. */
  counted: Hunk[] = [];
  hidden: Uint8Array | null = null;
  layouts!: [SideLayout, SideLayout];
  heights: RowHeights;
  geom!: [PaneGeometry, PaneGeometry];
  /** Document versions the rows were computed for. */
  private rowsVersion: [number, number] = [0, 0];
  private filter: ViewFilter = { mode: "all", context: 3, minor: false };
  private cfg: ViewConfig;

  // Word wrap: natural (unpadded) height of each row's line per side, the
  // matched row heights, and the padding applied to each line.
  private natural: [Float64Array, Float64Array] = [new Float64Array(), new Float64Array()];
  private rowH: Float64Array | null = null;
  private pads: [Map<number, number>, Map<number, number>] = [new Map(), new Map()];

  private frame = 0;
  private unsync: () => void;
  /** The user's alignments and isolations. */
  readonly cons = new ConstraintModel();
  pending: PendingAlign | null = null;

  constructor(
    leftEl: HTMLElement,
    rightEl: HTMLElement,
    private readonly events: TextPanesEvents,
    config: ViewConfig,
  ) {
    this.cfg = config;
    this.heights = new RowHeights(config.lineHeight, 0);
    const pe: PaneEvents = {
      docChanged: (side, changes, oldDoc, newDoc) => {
        const dropped = this.cons.mapSide(side, changes, oldDoc, newDoc);
        if (this.pending?.side === side) this.pending = null;
        this.refreshMarkers();
        this.events.constraints();
        if (dropped) {
          const what = dropped === 1 ? "An alignment or isolation was" : `${dropped} alignments or isolations were`;
          this.events.notice(`${what} removed because ${dropped === 1 ? "its line was" : "their lines were"} deleted.`);
        }
        this.events.edited(side);
      },
      selection: (side) => this.events.cursor(side, this.cursorRow(side)),
      focus: (side) => this.events.focus(side),
      geometry: () => this.schedule(),
      contextMenu: (side, e, pos) => {
        const pane = this.pane(side);
        const doc = pane.view.state.doc;
        let sel = pane.view.state.selection.main;
        const inSel = !sel.empty && pos >= sel.from && pos <= sel.to;
        if (!inSel) {
          pane.view.dispatch({ selection: { anchor: pos } });
          sel = pane.view.state.selection.main;
        }
        const num = doc.lineAt(pos).number;
        let lines: Range = [num, num];
        if (inSel) {
          const first = doc.lineAt(sel.from).number;
          let last = doc.lineAt(sel.to).number;
          // A selection ending at the start of a line doesn't include it.
          if (last > first && doc.line(last).from === sel.to) last--;
          lines = [first, last];
        }
        const onGap = !!(e.target as Element | null)?.closest?.(".cm-gap");
        this.events.contextMenu(side, e, this.rowOfLine(side, num), { line: num, lines, onGap, empty: doc.length === 0 });
      },
    };
    this.panes = [new Pane(leftEl, 1, pe, [], this.paneConfig(1)), new Pane(rightEl, 2, pe, [], this.paneConfig(2))];
    this.unsync = syncScroll(this.panes[0].view.scrollDOM, this.panes[1].view.scrollDOM, () => this.scrollMap());
    this.relayout();
  }

  pane(side: Side): Pane {
    return this.panes[side - 1]!;
  }

  private paneConfig(side: Side): PaneConfig {
    return {
      readOnly: this.cfg.readOnly[side - 1]!,
      wrap: this.cfg.wrap,
      whitespace: this.cfg.whitespace,
      tabWidth: this.cfg.tabWidth,
      language: this.cfg.languages[side - 1] ?? null,
    };
  }

  /** Loads both documents and their diff (with its constraints). */
  load(left: string[], right: string[], d: DiffData) {
    this.panes[0].setDoc(left, this.paneConfig(1));
    this.panes[1].setDoc(right, this.paneConfig(2));
    this.pending = null;
    this.cons.load(d.constraints);
    this.setDiff(d);
  }

  /** Replaces one side's document (a reload of that side) and the diff. */
  loadSide(side: Side, lines: string[], d: DiffData) {
    this.pane(side).setDoc(lines, this.paneConfig(side));
    this.pending = null;
    this.cons.load(d.constraints);
    this.setDiff(d);
  }

  // --- alignments and isolations (Phase 4) ---

  /** The constraints to send with a re-diff. */
  constraintsJSON(): ConstraintSet {
    return this.cons.toJSON();
  }

  /** Starts Align With: the lines on this side wait for a pick on the other. */
  startAlign(side: Side, lines: Range) {
    this.pending = { side, lines };
    this.refreshMarkers();
    this.events.constraints();
  }

  cancelAlign() {
    if (!this.pending) return;
    this.pending = null;
    this.refreshMarkers();
    this.events.constraints();
  }

  /** Finishes Align With with lines on the other side; returns how many older constraints it replaced. */
  finishAlign(side: Side, lines: Range): number {
    const p = this.pending;
    if (!p || p.side === side) return 0;
    const [left, right] = side === 2 ? [p.lines, lines] : [lines, p.lines];
    this.pending = null;
    return this.changed(this.cons.addAnchor(left, right));
  }

  isolate(side: Side, lines: Range): number {
    return this.changed(this.cons.addIsolation(side, lines));
  }

  removeConstraint(id: number) {
    this.cons.remove(id);
    this.changed(0);
  }

  clearConstraints() {
    this.cons.clear();
    this.pending = null;
    this.changed(0);
  }

  private changed(n: number): number {
    this.refreshMarkers();
    this.events.constraints();
    return n;
  }

  /** Redraws both panes' gutter markers. */
  refreshMarkers() {
    for (const s of SIDES) {
      const m = this.cons.markers(s);
      if (this.pending?.side === s) {
        for (let n = this.pending.lines[0]; n <= this.pending.lines[1]; n++) m.set(n, "mk-pending");
      }
      this.pane(s).setMarkers(m);
    }
  }

  /** Current document versions, to send with a re-diff request. */
  versions(): [number, number] {
    return [this.panes[0].version, this.panes[1].version];
  }

  /** True when edits have happened since the rows were computed. */
  stale(): boolean {
    return this.panes[0].version !== this.rowsVersion[0] || this.panes[1].version !== this.rowsVersion[1];
  }

  /** Applies a diff of the current documents. */
  setDiff(d: DiffData) {
    this.rows = d.rows;
    this.spans = d.spans;
    this.hunks = d.hunks;
    this.rowsVersion = this.versions();
    this.refreshMarkers();
    this.natural = [new Float64Array(d.rows.length).fill(NaN), new Float64Array(d.rows.length).fill(NaN)];
    this.pads = [new Map(), new Map()];
    this.rowH = null;
    this.restyle();
    this.refilter();
  }

  setFilter(f: ViewFilter) {
    const minorChanged = f.minor !== this.filter.minor;
    this.filter = { ...f };
    if (minorChanged) this.restyle();
    this.refilter();
  }

  configure(c: ViewConfig) {
    const wrapChanged = c.wrap !== this.cfg.wrap || c.lineHeight !== this.cfg.lineHeight;
    this.cfg = { ...c, readOnly: [...c.readOnly] };
    for (const s of SIDES) this.pane(s).configure(this.paneConfig(s));
    if (wrapChanged) {
      this.natural.forEach((a) => a.fill(NaN));
      this.pads = [new Map(), new Map()];
      this.rowH = null;
      this.relayout();
    }
  }

  private restyle() {
    for (const s of SIDES) {
      const p = this.pane(s);
      p.setRowDecorations(rowDecorations(p.view.state.doc, this.rows, this.spans, s, this.filter.minor));
      p.setChangeKinds(changeKinds(this.rows, s, this.filter.minor));
    }
  }

  private refilter() {
    this.counted = countedHunks(this.hunks, this.filter.minor);
    this.hidden = hiddenRows(this.rows.length, this.counted, this.filter);
    this.relayout();
  }

  /** Rebuilds fillers, collapsed sections and wrap padding. */
  private relayout() {
    const n = this.rows.length;
    this.heights = new RowHeights(this.cfg.lineHeight, n, this.cfg.wrap && this.rowH ? this.rowH : undefined);
    this.layouts = [
      sideLayout(this.rows, 1, this.hidden, lineCount(this.panes[0].view.state.doc)),
      sideLayout(this.rows, 2, this.hidden, lineCount(this.panes[1].view.state.doc)),
    ];
    for (const s of SIDES) {
      const p = this.pane(s);
      p.setLayoutDecorations(layoutDecorations(p.view.state.doc, this.layouts[s - 1]!, this.heights, this.cfg.wrap ? this.pads[s - 1]! : null));
    }
    this.geom = [
      new PaneGeometry(this.panes[0].view, this.layouts[0], this.rows, this.heights),
      new PaneGeometry(this.panes[1].view, this.layouts[1], this.rows, this.heights),
    ];
    this.schedule();
  }

  /** Coalesces measurement and overlay redraws into one per frame. */
  private schedule() {
    if (this.frame) return;
    this.frame = requestAnimationFrame(() => {
      this.frame = 0;
      if (this.cfg.wrap && !this.stale() && this.measureWrap()) return; // relayout schedules again
      this.events.viewport();
    });
  }

  /**
   * Word wrap: makes each visible row as tall on both sides by padding the
   * shorter line. Returns true if anything changed (and relaid out). Rows
   * off screen keep their last measurement; synced scrolling goes through
   * the row at the top, so they line up once they're scrolled into view.
   */
  private measureWrap(): boolean {
    const n = this.rows.length;
    if (n === 0) return false;
    for (const s of SIDES) {
      const view = this.pane(s).view;
      const layout = this.layouts[s - 1]!;
      const nat = this.natural[s - 1]!;
      const pads = this.pads[s - 1]!;
      for (const b of view.viewportLineBlocks) {
        const subs = Array.isArray(b.type) ? (b.type as typeof view.viewportLineBlocks) : [b];
        for (const sub of subs) {
          if (sub.widget) continue;
          const num = view.state.doc.lineAt(sub.from).number;
          if (layout.phantom || this.rows[layout.rowOfLine[num]!]?.[s] !== num) continue;
          if (this.hidden?.[layout.rowOfLine[num]!]) continue;
          nat[layout.rowOfLine[num]!] = sub.height - (pads.get(num) ?? 0);
        }
      }
    }
    const lh = this.cfg.lineHeight;
    const rowH = new Float64Array(n);
    const newPads: [Map<number, number>, Map<number, number>] = [new Map(), new Map()];
    for (let r = 0; r < n; r++) {
      const row = this.rows[r]!;
      const l = row[1] ? this.natural[0][r]! : NaN;
      const rt = row[2] ? this.natural[1][r]! : NaN;
      const h = Math.max(lh, Number.isNaN(l) ? lh : l, Number.isNaN(rt) ? lh : rt);
      rowH[r] = h;
      for (const s of SIDES) {
        const nat = s === 1 ? l : rt;
        if (!Number.isNaN(nat) && h - nat > 0.5) newPads[s - 1]!.set(row[s], Math.round((h - nat) * 100) / 100);
      }
    }
    const old = this.rowH;
    let changed = !old || old.length !== n;
    for (let r = 0; !changed && r < n; r++) if (Math.abs(old![r]! - rowH[r]!) > 0.5) changed = true;
    for (const s of [0, 1] as const) {
      if (changed) break;
      if (newPads[s].size !== this.pads[s].size) changed = true;
      else for (const [k, v] of newPads[s]) if (Math.abs((this.pads[s].get(k) ?? -99) - v) > 0.5) changed = true;
    }
    if (!changed) return false;
    this.rowH = rowH;
    this.pads = newPads;
    this.relayout();
    return true;
  }

  private scrollMap(): ScrollMap {
    if (!this.cfg.wrap) return samePosition;
    return (src, dst) => {
      const [gs, gd] = src === this.panes[0].view.scrollDOM ? [this.geom[0], this.geom[1]] : [this.geom[1], this.geom[0]];
      const { row, frac } = gs.rowAt(src.scrollTop - docTop(gs.view));
      const a = gd.rowTop(row);
      const b = gd.rowTop(row + 1);
      return { top: a + frac * Math.max(0, b - a) + docTop(gd.view), left: dst.scrollLeft };
    };
  }

  /** Row of a 1-based line of side. */
  rowOfLine(side: Side, num: number): number {
    if (this.stale()) return -1;
    return this.layouts[side - 1]!.rowOfLine[num] ?? -1;
  }

  /** Row of the cursor in side, or -1 while the rows are stale. */
  cursorRow(side: Side): number {
    const p = this.pane(side);
    if (p.view.state.doc.length === 0 && this.layouts?.[side - 1]?.phantom) return -1;
    return this.rowOfLine(side, p.cursorLine());
  }

  /** Text of side's line in row, or null for a filler. */
  lineText(side: Side, row: number): string | null {
    const num = this.rows[row]?.[side] ?? 0;
    const doc = this.pane(side).view.state.doc;
    if (!num || num > lineCount(doc) || this.stale()) return null;
    return doc.line(num).text;
  }

  /**
   * Scrolls row to a third of the way down and puts the cursor on it in
   * each side that has a line there.
   */
  scrollToRow(row: number) {
    if (row < 0 || row >= this.rows.length) return;
    for (const s of SIDES) {
      const num = this.rows[row]![s];
      if (num) this.pane(s).setCursorLine(num);
    }
    const place = () => {
      for (const s of SIDES) {
        const v = this.pane(s).view;
        const top = this.geom[s - 1]!.rowTop(row) + docTop(v) - v.scrollDOM.clientHeight / 3;
        setScroll(v.scrollDOM, Math.max(0, top), v.scrollDOM.scrollLeft);
      }
    };
    place();
    // With word wrap, rows above may only now be measured; place again.
    if (this.cfg.wrap) requestAnimationFrame(() => requestAnimationFrame(place));
  }

  /** Scrolls so row y-fraction f of the whole comparison is centred (overview map). */
  scrollToFraction(f: number) {
    const n = this.rows.length;
    if (n === 0) return;
    const row = Math.min(n - 1, Math.max(0, Math.floor(f * n)));
    for (const s of SIDES) {
      const v = this.pane(s).view;
      const top = this.geom[s - 1]!.rowTop(row) + docTop(v) - v.scrollDOM.clientHeight / 2;
      setScroll(v.scrollDOM, Math.max(0, top), v.scrollDOM.scrollLeft);
    }
  }

  /** The hunk (in all hunks) containing row, or -1. */
  hunkAtRow(row: number): number {
    return hunkAt(this.hunks, row);
  }

  /**
   * Copies rows [s, e) from side `from` to the other side as one undo step.
   * Returns an error message, or "" on success.
   */
  copyRows(s: number, e: number, from: Side): string {
    if (this.stale()) return "The comparison is updating; try again.";
    const dst = this.pane(other(from));
    if (dst.readOnly) return `The ${other(from) === 1 ? "left" : "right"} side is read-only.`;
    const change = copyRows(this.rows, s, e, from, this.pane(from).view.state.doc, dst.view.state.doc);
    if (change) dst.apply(change);
    return "";
  }

  copyAll(from: Side): string {
    const dst = this.pane(other(from));
    if (dst.readOnly) return `The ${other(from) === 1 ? "left" : "right"} side is read-only.`;
    const src = this.pane(from).view.state.doc;
    // Per hunk when the rows are current, so the view stays put; one
    // trimmed change otherwise.
    const changes = this.stale() ? copyAll(src, dst.view.state.doc) : copyAllRows(this.rows, this.hunks, from, src, dst.view.state.doc);
    if (changes && (!Array.isArray(changes) || changes.length)) dst.apply(changes);
    return "";
  }

  /** Replaces side's whole text (paste to replace side) as one undo step. */
  replaceAll(side: Side, text: string): string {
    const p = this.pane(side);
    if (p.readOnly) return `The ${side === 1 ? "left" : "right"} side is read-only.`;
    const change = minimalChange(p.view.state.doc.toString(), text.replace(/\r\n?/g, "\n"));
    if (change) p.apply(change, "input.paste");
    return "";
  }

  destroy() {
    if (this.frame) cancelAnimationFrame(this.frame);
    this.unsync();
    this.panes.forEach((p) => p.destroy());
  }
}
