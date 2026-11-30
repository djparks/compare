// Which syntax-highlighting mode a file gets, by name. Pure, so it can be
// tested without loading any mode (see syntax.ts for the modes).

/** Mode keys, as syntax.ts knows them. */
export type LangKey =
  | "go" | "javascript" | "typescript" | "json" | "c" | "cpp" | "java" | "csharp" | "kotlin" | "scala"
  | "objectivec" | "dart" | "python" | "shell" | "yaml" | "toml" | "rust" | "ruby" | "swift" | "sql"
  | "css" | "scss" | "less" | "xml" | "html" | "properties" | "dockerfile" | "diff" | "perl" | "lua"
  | "r" | "powershell" | "protobuf";

const BY_EXT: Record<string, LangKey> = {
  go: "go",
  js: "javascript", mjs: "javascript", cjs: "javascript", jsx: "javascript",
  ts: "typescript", tsx: "typescript", mts: "typescript", cts: "typescript",
  json: "json", jsonc: "json", geojson: "json",
  c: "c", h: "c",
  cc: "cpp", cpp: "cpp", cxx: "cpp", hpp: "cpp", hh: "cpp", hxx: "cpp",
  java: "java", cs: "csharp", kt: "kotlin", kts: "kotlin", scala: "scala",
  m: "objectivec", mm: "objectivec", dart: "dart",
  py: "python", pyw: "python", pyi: "python",
  sh: "shell", bash: "shell", zsh: "shell", ksh: "shell",
  yaml: "yaml", yml: "yaml", toml: "toml",
  rs: "rust", rb: "ruby", swift: "swift", sql: "sql",
  css: "css", scss: "scss", less: "less",
  xml: "xml", xsd: "xml", xsl: "xml", xslt: "xml", svg: "xml", plist: "xml", csproj: "xml",
  html: "html", htm: "html", xhtml: "html", svelte: "html", vue: "html",
  properties: "properties", ini: "properties", cfg: "properties", conf: "properties", env: "properties",
  diff: "diff", patch: "diff",
  pl: "perl", pm: "perl", lua: "lua", r: "r", ps1: "powershell", psm1: "powershell", proto: "protobuf",
};

const BY_NAME: Record<string, LangKey> = {
  dockerfile: "dockerfile",
  makefile: "shell",
  gnumakefile: "shell",
  ".bashrc": "shell",
  ".zshrc": "shell",
  ".profile": "shell",
  ".gitignore": "properties",
  ".editorconfig": "properties",
  "go.mod": "go",
};

/** The mode for a file path, or null for plain text. */
export function languageFor(path: string): LangKey | null {
  const name = (path.split(/[\\/]/).pop() ?? "").toLowerCase();
  if (BY_NAME[name]) return BY_NAME[name]!;
  if (name.startsWith("dockerfile")) return "dockerfile";
  const dot = name.lastIndexOf(".");
  if (dot <= 0 && !name.startsWith(".")) return null;
  return BY_EXT[name.slice(dot + 1)] ?? null;
}
