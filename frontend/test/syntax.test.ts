import { ensureSyntaxTree } from "@codemirror/language";
import { EditorState } from "@codemirror/state";
import { classHighlighter, highlightTree } from "@lezer/highlight";
import { describe, expect, it } from "vitest";
import { syntaxExtension } from "../src/lib/syntax";

// Real highlighting end to end. This failed silently in the app when npm
// installed several copies of @lezer/common: node props are numbered per
// copy, so the highlighter read the wrong prop and crashed.
describe("syntax highlighting", () => {
  it("highlights Go", () => {
    const state = EditorState.create({ doc: 'package main\nfunc f() string { return "hi" } // note\n', extensions: [syntaxExtension("go")] });
    const tree = ensureSyntaxTree(state, state.doc.length, 5000)!;
    const out: Record<string, string> = {};
    highlightTree(tree, classHighlighter, (from, to, cls) => (out[state.sliceDoc(from, to)] = cls));
    expect(out["package"]).toBe("tok-keyword");
    expect(out['"hi"']).toBe("tok-string");
    expect(out["// note"]).toBe("tok-comment");
  });
  it("leaves plain text alone", () => {
    expect(syntaxExtension(null)).toEqual([]);
  });
});
