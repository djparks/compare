import { describe, expect, it } from "vitest";
import { shortcutsMarkdown } from "../src/lib/keymap";
import current from "../../docs/SHORTCUTS.md?raw";

// docs/SHORTCUTS.md is generated from the keymap. After changing shortcuts,
// run: UPDATE_DOCS=1 npx vitest run test/docs.test.ts
describe("docs/SHORTCUTS.md", () => {
  it("matches the keymap", async () => {
    const want = shortcutsMarkdown();
    // @ts-expect-error -- process exists when vitest runs in Node
    const env = globalThis.process?.env as Record<string, string> | undefined;
    if (env?.UPDATE_DOCS) {
      // @ts-expect-error -- Node's fs, available under vitest
      const fs = await import("node:fs");
      fs.writeFileSync(new URL("../../docs/SHORTCUTS.md", import.meta.url), want);
      return;
    }
    expect(current).toBe(want);
  });
});
