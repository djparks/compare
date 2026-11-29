// Phase 0.5 spike: two CodeMirror panes fed by Go-computed aligned rows.
//
// The question this answers: can CodeMirror render alignment *without* fake
// blank lines in the documents? Each pane's document holds only that side's
// real lines (so editing, undo and saving stay natural later); the gaps are
// block-widget "filler" decorations exactly N line-heights tall. Because
// every aligned row is then exactly one line-height on both sides, the two
// panes have identical scroll heights and row i sits at y = i * LINE_H in
// both, which makes synced scrolling a plain scrollTop copy.

import { EditorState } from "@codemirror/state";
import { EditorView, lineNumbers } from "@codemirror/view";
import { LINE_H, buildDecorations, diffStarts as findDiffStarts, fromAlignedRows } from "./align.js";
import "./style.css";

function makeEditor(parent, lines, rows, side) {
  const doc = lines.join("\n");
  const decorations = buildDecorations(EditorState.create({ doc }).doc, lines.length, rows, side);
  return new EditorView({
    parent,
    state: EditorState.create({
      doc,
      extensions: [
        lineNumbers(),
        EditorState.readOnly.of(true), // editing + re-diff is Phase 3.8
        EditorView.decorations.of(decorations),
      ],
    }),
  });
}

// --- synced scrolling ------------------------------------------------------

// Programmatic scrolls record the position they set. The scroll event that
// position causes is recognized by value and ignored, so it can't echo back.
// (A time-based guard, e.g. clearing a flag on the next animation frame, is
// not enough: the echo can arrive a frame later and undo a newer jump. Found
// by pressing F8 repeatedly in the spike.)
const expected = new WeakMap(); // scroller -> {top, left}

function setScroll(scroller, top, left) {
  if (Math.abs(scroller.scrollTop - top) < 1 && Math.abs(scroller.scrollLeft - left) < 1) return; // no event will fire
  scroller.scrollTop = top;
  scroller.scrollLeft = left;
  // Store what the browser actually applied: it clamps (e.g. scrollLeft when
  // this pane's lines are shorter), and the echo event carries the clamped value.
  expected.set(scroller, { top: scroller.scrollTop, left: scroller.scrollLeft });
}

function syncScroll(a, b) {
  const follow = (src, dst) => () => {
    const exp = expected.get(src);
    if (exp) {
      expected.delete(src);
      if (Math.abs(src.scrollTop - exp.top) < 1 && Math.abs(src.scrollLeft - exp.left) < 1) return; // our own echo
    }
    setScroll(dst, src.scrollTop, src.scrollLeft);
  };
  a.scrollDOM.addEventListener("scroll", follow(a.scrollDOM, b.scrollDOM), { passive: true });
  b.scrollDOM.addEventListener("scroll", follow(b.scrollDOM, a.scrollDOM), { passive: true });
}

// --- state + rendering -----------------------------------------------------

let editors = [];
let diffStarts = [];
let current = -1;
let stats = {};

function render(view) {
  const t0 = performance.now();
  editors.forEach((e) => e.destroy());
  document.getElementById("left-name").textContent = view.leftName;
  document.getElementById("right-name").textContent = view.rightName;
  const left = makeEditor(document.getElementById("left"), view.left || [], view.rows, 1);
  const right = makeEditor(document.getElementById("right"), view.right || [], view.rows, 2);
  syncScroll(left, right);
  editors = [left, right];
  diffStarts = findDiffStarts(view.rows);
  current = -1;

  // Measure after layout so the render time includes CodeMirror's first paint.
  requestAnimationFrame(() => {
    stats.renderMs = performance.now() - t0;
    stats.rows = view.rows.length;
    stats.diffMs = view.diffMillis;
    stats.heights = editors.map((e) => e.scrollDOM.scrollHeight);
    updateStatus();
  });
}

function updateStatus() {
  const s = stats;
  const [hl, hr] = s.heights || [];
  const parts = [
    `${s.source}`,
    `${s.rows?.toLocaleString()} rows`,
    `${diffStarts.length} diffs`,
    current >= 0 ? `diff ${current + 1} of ${diffStarts.length}` : null,
    s.diffMs != null ? `Go diff ${s.diffMs.toFixed(1)} ms` : null,
    s.bridgeMs != null ? `bridge ${s.bridgeMs.toFixed(0)} ms` : null,
    s.payloadKB != null ? `payload ${s.payloadKB.toLocaleString()} KB` : null,
    s.renderMs != null ? `render ${s.renderMs.toFixed(0)} ms` : null,
    hl != null ? `scroll heights ${hl}/${hr} ${hl === hr ? "✓ equal" : "✗ MISMATCH"}` : null,
  ];
  document.getElementById("status").textContent = parts.filter(Boolean).join("  ·  ");
}

function goToDiff(delta) {
  if (diffStarts.length === 0) return;
  current = Math.max(0, Math.min(diffStarts.length - 1, current + delta));
  const row = diffStarts[current];
  // Row i is at the same y in both panes, so set both directly.
  const top = Math.max(0, row * LINE_H - editors[0].scrollDOM.clientHeight / 3);
  for (const e of editors) setScroll(e.scrollDOM, top, e.scrollDOM.scrollLeft);
  updateStatus();
}

// --- data sources ------------------------------------------------------------

const goApp = () => window.go?.main?.App;

async function load(fetchView, source) {
  const t0 = performance.now();
  try {
    const view = await fetchView();
    stats = { source, bridgeMs: performance.now() - t0, payloadKB: Math.round(JSON.stringify(view).length / 1024) };
    render(view);
  } catch (err) {
    document.getElementById("status").textContent = `error: ${err}`;
  }
}

function loadSample(n) {
  if (goApp()) return load(() => goApp().Sample(n), `Go sample ${n}`);
  // Browser-only mode (vite dev without Wails): static sample from public/.
  return load(async () => fromAlignedRows(await (await fetch("sample.json")).json()), "static sample.json");
}

document.querySelectorAll("[data-sample]").forEach((b) =>
  b.addEventListener("click", () => loadSample(Number(b.dataset.sample))),
);
document.getElementById("compare").addEventListener("click", () => {
  const l = document.getElementById("left-path").value.trim();
  const r = document.getElementById("right-path").value.trim();
  if (goApp() && l && r) load(() => goApp().Compare(l, r), "files");
});
document.getElementById("next").addEventListener("click", () => goToDiff(+1));
document.getElementById("prev").addEventListener("click", () => goToDiff(-1));
window.addEventListener("keydown", (e) => {
  if (e.key === "F8") goToDiff(+1);
  if (e.key === "F7") goToDiff(-1);
});

if (goApp()) load(() => goApp().Initial(), "Go initial");
else loadSample(0);
