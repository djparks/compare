// Syntax highlighting with CodeMirror's stream-parser ("legacy") modes:
// one small tokenizer per language, coloured by CSS classes (tok-*) so the
// theme's light and dark colours apply.

import { StreamLanguage, syntaxHighlighting, type StreamParser } from "@codemirror/language";
import { c, cpp, csharp, dart, java, kotlin, objectiveC, scala } from "@codemirror/legacy-modes/mode/clike";
import { css, less, sCSS } from "@codemirror/legacy-modes/mode/css";
import { diff } from "@codemirror/legacy-modes/mode/diff";
import { dockerFile } from "@codemirror/legacy-modes/mode/dockerfile";
import { go } from "@codemirror/legacy-modes/mode/go";
import { javascript, json, typescript } from "@codemirror/legacy-modes/mode/javascript";
import { lua } from "@codemirror/legacy-modes/mode/lua";
import { perl } from "@codemirror/legacy-modes/mode/perl";
import { powerShell } from "@codemirror/legacy-modes/mode/powershell";
import { properties } from "@codemirror/legacy-modes/mode/properties";
import { protobuf } from "@codemirror/legacy-modes/mode/protobuf";
import { python } from "@codemirror/legacy-modes/mode/python";
import { r } from "@codemirror/legacy-modes/mode/r";
import { ruby } from "@codemirror/legacy-modes/mode/ruby";
import { rust } from "@codemirror/legacy-modes/mode/rust";
import { shell } from "@codemirror/legacy-modes/mode/shell";
import { standardSQL } from "@codemirror/legacy-modes/mode/sql";
import { swift } from "@codemirror/legacy-modes/mode/swift";
import { toml } from "@codemirror/legacy-modes/mode/toml";
import { html, xml } from "@codemirror/legacy-modes/mode/xml";
import { yaml } from "@codemirror/legacy-modes/mode/yaml";
import type { Extension } from "@codemirror/state";
import { classHighlighter } from "@lezer/highlight";
import type { LangKey } from "./languages";

const MODES: Record<LangKey, StreamParser<any>> = {
  go, javascript, typescript, json, c, cpp, java, csharp, kotlin, scala, objectivec: objectiveC, dart,
  python, shell, yaml, toml, rust, ruby, swift, sql: standardSQL, css, scss: sCSS, less, xml, html,
  properties, dockerfile: dockerFile, diff, perl, lua, r, powershell: powerShell, protobuf,
};

const cache = new Map<LangKey, Extension>();

/** The highlighting extension for a mode (nothing for null). */
export function syntaxExtension(key: LangKey | null): Extension {
  if (!key) return [];
  let ext = cache.get(key);
  if (!ext) {
    ext = [StreamLanguage.define(MODES[key]), syntaxHighlighting(classHighlighter)];
    cache.set(key, ext);
  }
  return ext;
}
