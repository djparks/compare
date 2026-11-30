import { describe, expect, it } from "vitest";
import {
  describeActions,
  expandDifferences,
  filterRows,
  joinPath,
  parentIndex,
  rangeOf,
  statusMark,
  summarize,
  topmost,
  visibleRows,
} from "../src/lib/foldertree";
import type { FolderItem, FolderRow, FolderStatus, SideName } from "../src/lib/types";

const item = (name: string): FolderItem => ({ path: name, name, size: 1, modTime: "", mode: 0 });

/** Builds rows from "depth:name:status[:newer]" lines; names ending in / are folders. */
function rows(spec: string[]): FolderRow[] {
  const out: FolderRow[] = spec.map((s) => {
    const [d, name, status, newer] = s.split(":") as [string, string, FolderStatus, SideName | undefined];
    const dir = name.endsWith("/");
    const n = dir ? name.slice(0, -1) : name;
    return {
      key: n,
      name: n,
      depth: +d,
      end: 0,
      dir,
      status,
      newer,
      left: status === "right-only" ? null : item(n),
      right: status === "left-only" ? null : item(n),
    };
  });
  // Fill in end (index after the subtree).
  for (let i = 0; i < out.length; i++) {
    let j = i + 1;
    while (j < out.length && out[j]!.depth > out[i]!.depth) j++;
    out[i]!.end = j;
  }
  return out;
}

const tree = rows([
  "0:src/:different", //      0
  "1:a.go:same", //           1
  "1:b.go:different:left", // 2
  "1:gen/:same", //           3
  "2:x.go:same", //           4
  "0:docs/:left-only", //     5
  "1:readme:left-only", //    6
  "0:empty/:right-only", //   7
  "0:top.txt:different:right", // 8
]);

describe("folder tree", () => {
  it("filters files and keeps the folders above them", () => {
    const names = (f: Parameters<typeof filterRows>[1]) =>
      filterRows(tree, f)
        .map((k, i) => (k ? tree[i]!.name : null))
        .filter(Boolean);
    expect(names("all")).toHaveLength(9);
    expect(names("diffs")).toEqual(["src", "b.go", "docs", "readme", "empty", "top.txt"]);
    expect(names("orphans")).toEqual(["docs", "readme", "empty"]);
    expect(names("same")).toEqual(["src", "a.go", "gen", "x.go"]);
    expect(names("newer-left")).toEqual(["src", "b.go"]);
    expect(names("newer-right")).toEqual(["top.txt"]);
  });

  it("hides what's inside collapsed folders", () => {
    const keep = filterRows(tree, "all");
    expect(visibleRows(tree, keep, new Set())).toEqual([0, 5, 7, 8]);
    expect(visibleRows(tree, keep, new Set(["src"]))).toEqual([0, 1, 2, 3, 5, 7, 8]);
    expect(visibleRows(tree, keep, new Set(["src", "gen", "docs"]))).toEqual([0, 1, 2, 3, 4, 5, 6, 7, 8]);
    // A collapsed parent hides an expanded child.
    expect(visibleRows(tree, keep, new Set(["gen"]))).toEqual([0, 5, 7, 8]);
    expect(visibleRows(tree, filterRows(tree, "diffs"), new Set(["src", "docs"]))).toEqual([0, 2, 5, 6, 7, 8]);
  });

  it("opens folders that hold differences", () => {
    expect([...expandDifferences(tree)]).toEqual(["src"]);
  });

  it("finds parents and ranges", () => {
    expect(parentIndex(tree, 4)).toBe(3);
    expect(parentIndex(tree, 3)).toBe(0);
    expect(parentIndex(tree, 5)).toBe(-1);
    expect(rangeOf([0, 2, 5, 7], 3, 1)).toEqual([2, 5, 7]);
  });

  it("joins paths with the root's separator", () => {
    expect(joinPath("/a/b", "c/d.txt")).toBe("/a/b/c/d.txt");
    expect(joinPath("/", "x")).toBe("/x");
    expect(joinPath("C:\\work", "c/d.txt")).toBe("C:\\work\\c\\d.txt");
    expect(joinPath("/a", "")).toBe("/a");
  });

  it("summarizes", () => {
    const z = { same: 0, unimportant: 0, different: 0, leftOnly: 0, rightOnly: 0, errors: 0, leftNewer: 0, rightNewer: 0 };
    expect(summarize(z)).toBe("No files");
    expect(summarize({ ...z, same: 3 })).toBe("All 3 files the same");
    expect(summarize({ ...z, same: 1, unimportant: 1 })).toBe("2 files the same (1 with unimportant differences)");
    expect(summarize({ ...z, same: 4, different: 2, leftOnly: 1, errors: 1 })).toBe("2 different, 1 left only, 1 error · 4 same");
    expect(statusMark({ status: "different", newer: "right", dir: false })).toBe("▶");
  });

  it("drops keys inside another selected folder", () => {
    expect(topmost(["a/b", "a", "c", "ab", "a/b/c"])).toEqual(["a", "ab", "c"]);
  });

  it("totals a plan", () => {
    expect(
      describeActions([
        { kind: "copy", size: 10, overwrite: true },
        { kind: "copy", size: 5, overwrite: false },
        { kind: "delete", size: 3, overwrite: false },
        { kind: "rmdir", size: 0, overwrite: false },
        { kind: "mkdir", size: 0, overwrite: false },
      ]),
    ).toEqual({ copies: 2, deletes: 2, folders: 1, overwrites: 1, bytes: 15 });
  });
});
