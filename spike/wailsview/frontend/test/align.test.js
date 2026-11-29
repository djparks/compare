// Run with: npm test
// Checks the invariant that makes synced scrolling work: on each side,
// real document lines + filler rows === number of aligned rows.

import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync, existsSync } from "node:fs";
import { Text } from "@codemirror/state";
import { buildDecorations, diffStarts, fromAlignedRows } from "../src/align.js";

function visualRows(lines, rows, side) {
  const doc = Text.of(lines.length ? lines : [""]);
  let filler = 0;
  const set = buildDecorations(doc, lines.length, rows, side);
  set.between(0, doc.length, (from, to, deco) => {
    if (deco.spec.block) filler += deco.spec.widget.rows;
  });
  return doc.lines + filler;
}

function check(view) {
  for (const side of [1, 2]) {
    const lines = side === 1 ? view.left : view.right;
    assert.equal(visualRows(lines, view.rows, side), Math.max(1, view.rows.length), `side ${side}`);
  }
}

// [kind, leftNum, rightNum]
test("Beyond Compare example: changed row, no filler", () => {
  check({
    left: ["Gibberish", "1", "2", "3", "4"],
    right: ["Gibberish", "1", "2", "5", "4"],
    rows: [[0, 1, 1], [0, 2, 2], [0, 3, 3], [1, 4, 4], [0, 5, 5]],
  });
});

test("Isolated form: left-only then right-only", () => {
  check({
    left: ["Gibberish", "1", "2", "3", "4"],
    right: ["Gibberish", "1", "2", "5", "4"],
    rows: [[0, 1, 1], [0, 2, 2], [0, 3, 3], [2, 4, 0], [3, 0, 4], [0, 5, 5]],
  });
});

test("filler at start and end", () => {
  check({ left: ["b"], right: ["a", "b", "c"], rows: [[3, 0, 1], [0, 1, 2], [3, 0, 3]] });
});

test("one side empty", () => {
  check({ left: [], right: ["x", "y"], rows: [[3, 0, 1], [3, 0, 2]] });
  check({ left: ["x", "y", "z"], right: [], rows: [[2, 1, 0], [2, 2, 0], [2, 3, 0]] });
});

test("diffStarts groups consecutive difference rows", () => {
  assert.deepEqual(diffStarts([[0], [1], [2], [0], [3], [0]]), [1, 4]);
});

test("generated 2k sample (public/sample.json)", { skip: !existsSync(new URL("../public/sample.json", import.meta.url)) }, () => {
  const view = fromAlignedRows(JSON.parse(readFileSync(new URL("../public/sample.json", import.meta.url))));
  check(view);
  assert.ok(diffStarts(view.rows).length > 10);
});
