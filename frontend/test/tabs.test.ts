import { describe, expect, it } from "vitest";
import { baseName, closeTab, cycleTab, initialTabs, openTab, tabTitle, updateTab } from "../src/lib/tabs";
import { formatSize, relativeTime } from "../src/lib/format";

const a = { kind: "text" as const, left: "/x/a.txt", right: "/y/a.txt" };
const b = { kind: "text" as const, left: "/x/b.txt", right: "/y/c.txt" };

describe("tabs", () => {
  it("opens tabs and focuses an existing one instead of duplicating", () => {
    let t = openTab(initialTabs(), a);
    t = openTab(t, b);
    expect(t.list.map((x) => x.id)).toEqual([0, 1, 2]);
    expect(t.active).toBe(2);
    t = openTab(t, a);
    expect(t.list).toHaveLength(3);
    expect(t.active).toBe(1);
    // Same paths but a different kind is a different comparison.
    t = openTab(t, { ...a, kind: "folder" });
    expect(t.list).toHaveLength(4);
  });

  it("closes tabs, moving focus right then left, and never closes Home", () => {
    let t = openTab(openTab(openTab(initialTabs(), a), b), { ...b, left: "/z" });
    t = { ...t, active: 2 };
    t = closeTab(t, 2);
    expect(t.list.map((x) => x.id)).toEqual([0, 1, 3]);
    expect(t.active).toBe(3); // right neighbour
    t = closeTab(t, 3);
    expect(t.active).toBe(1); // no right neighbour: left
    expect(closeTab(t, 0)).toBe(t); // Home stays
    t = closeTab(t, 1);
    expect(t.active).toBe(0);
  });

  it("closing an inactive tab keeps focus", () => {
    let t = openTab(openTab(initialTabs(), a), b);
    t = closeTab(t, 1);
    expect(t.active).toBe(2);
  });

  it("cycles with wrap-around", () => {
    let t = openTab(openTab(initialTabs(), a), b); // active 2
    expect(cycleTab(t, 1).active).toBe(0);
    expect(cycleTab(t, -1).active).toBe(1);
    t = { ...t, active: 0 };
    expect(cycleTab(t, -1).active).toBe(2);
  });

  it("updates paths", () => {
    const t = updateTab(openTab(initialTabs(), a), 1, "/p", "/q");
    expect(t.list[1]).toMatchObject({ left: "/p", right: "/q" });
  });

  it("titles tabs", () => {
    expect(tabTitle({ id: 0, kind: "home" })).toBe("Home");
    expect(tabTitle({ id: 1, ...a })).toBe("a.txt");
    expect(tabTitle({ id: 2, kind: "sync", left: "/x/src", right: "/backup/src" })).toBe("Sync: src");
    expect(tabTitle({ id: 2, ...b })).toBe("b.txt ↔ c.txt");
    expect(baseName("C:\\work\\x.go")).toBe("x.go");
    expect(baseName("/dir/sub/")).toBe("sub");
  });
});

describe("format", () => {
  const now = new Date("2026-11-29T12:00:00Z");
  it("formats relative times", () => {
    expect(relativeTime("2026-11-29T11:59:30Z", now)).toBe("just now");
    expect(relativeTime("2026-11-29T11:45:00Z", now)).toBe("15 min ago");
    expect(relativeTime("2026-11-29T09:00:00Z", now)).toBe("3 h ago");
    expect(relativeTime("2026-11-28T10:00:00Z", now)).toBe("yesterday");
    expect(relativeTime("2026-11-25T12:00:00Z", now)).toBe("4 days ago");
    expect(relativeTime("not a date", now)).toBe("");
  });
  it("formats sizes", () => {
    expect(formatSize(512)).toBe("512 B");
    expect(formatSize(1536)).toBe("1.5 KB");
    expect(formatSize(20 * 1024 * 1024)).toBe("20 MB");
  });
});

describe("paths", () => {
  it("finds the folder part", async () => {
    const { dirName } = await import("../src/lib/format");
    expect(dirName("/a/b/c.txt")).toBe("/a/b");
    expect(dirName("/c.txt")).toBe("/");
    expect(dirName("c.txt")).toBe("");
    expect(dirName("C:\\work\\x.go")).toBe("C:\\work");
    expect(dirName("/a/b/")).toBe("/a");
  });
  it("shortens long paths from the left", async () => {
    const { shortenPath } = await import("../src/lib/format");
    expect(shortenPath("/short/path")).toBe("/short/path");
    expect(shortenPath("/Users/me/Developer/github.com/go-projects/compare/frontend/src", 30)).toBe("…/compare/frontend/src");
    expect(shortenPath("/x/averyveryveryveryverylongfoldername", 10)).toBe("…/averyveryveryveryverylongfoldername");
    expect(shortenPath("C:\\Users\\me\\very\\long\\windows\\path\\here", 20)).toBe("…\\windows\\path\\here");
  });
});

describe("sessions in tabs", () => {
  it("dedupes by session, titles by name, binds and unbinds", async () => {
    const { bindTab, openTab, initialTabs, tabTitle } = await import("../src/lib/tabs");
    let t = openTab(initialTabs(), { kind: "text", left: "/a", right: "/b", session: "s1", title: "Review" });
    // The same paths without a session focus that tab (one tab per pair).
    t = openTab(t, { kind: "text", left: "/a", right: "/b" });
    expect(t.list).toHaveLength(2);
    t = openTab(t, { kind: "text", left: "/c", right: "/d" });
    // The session's tab is found by session even after its paths changed.
    t = openTab(t, { kind: "text", left: "/x", right: "/y", session: "s1", title: "Review" });
    expect(t.list).toHaveLength(3);
    expect(t.active).toBe(1);
    expect(tabTitle(t.list[1]!)).toBe("Review");
    t = bindTab(t, 2, { id: "s2", name: "Other" });
    expect(tabTitle(t.list[2]!)).toBe("Other");
    // Binding again to the same session changes nothing (no new objects).
    expect(bindTab(t, 2, { id: "s2", name: "Other" })).toBe(t);
    t = bindTab(t, 2, null);
    expect(bindTab(t, 2, null)).toBe(t);
    expect(tabTitle(t.list[2]!)).toBe("c ↔ d");
    expect(tabTitle({ id: 9, kind: "sync", left: "/p", right: "/q", title: "Backup" })).toBe("Sync: Backup");
  });
});
