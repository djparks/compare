// Types mirroring the Go structs the backend returns (internal/ui,
// internal/settings, internal/rules). Keep field names in sync with their
// json tags.

export type Kind = "text" | "folder" | "sync" | "table";

export interface TabSpec {
  kind: Kind;
  left: string;
  right: string;
  /** A named session's ID, and its name (the tab's title). */
  session?: string;
  title?: string;
}

/** A named session (internal/ui.SessionInfo). */
export interface SessionInfo {
  id: string;
  name: string;
  group: string;
  kind: Kind;
  left: string;
  right: string;
  modified: string;
}

export interface InitialState {
  tabs: TabSpec[] | null;
  homeLeft: string;
  warning: string;
  version: string;
}

export interface CompareOptions {
  ignoreCase: boolean;
  ignoreLeadingSpace: boolean;
  ignoreTrailingSpace: boolean;
  ignoreSpaceChange: boolean;
  ignoreAllSpace: boolean;
  ignoreBlankLines: boolean;
  ignoreLineEndings: boolean;
}

export interface Settings {
  version: number;
  theme: "system" | "light" | "dark";
  fontFamily: string;
  /** Interface font ("" and 0: the system font, 13 px). */
  uiFontFamily: string;
  uiFontSize: number;
  syntax: boolean;
  palette: "default" | "colorblind";
  keymap: { preset: "default" | "bc"; custom: Record<string, string[]> };
  fontSize: number;
  tabWidth: number;
  compare: CompareOptions;
  algorithm: "histogram" | "myers";
  intraline: "word" | "char" | "none";
  fallbackEncoding: "Windows-1252" | "ISO-8859-1";
  wordWrap: boolean;
  showWhitespace: boolean;
  lineDetails: boolean;
  contextLines: number;
  folder: FolderOptions;
  sync: SyncDefaults;
  fileTypes: FileType[];
  ignorePatterns: string[];
  detectMoves: boolean;
  converters: Converter[];
}

/** A rule set for files by name (internal/rules.FileType). */
export interface FileType {
  name: string;
  patterns: string[];
  grammar: string;
  commentsUnimportant: boolean;
  /** 0: the settings' tab width. */
  tabWidth: number;
  /** "": the default fallback encoding. */
  encoding: string;
  /** null: the default compare options. */
  compare: CompareOptions | null;
}

export const EVERYTHING_ELSE = "Everything Else";

/** Treat Left on the left side as equal to Right on the right. */
export interface Replacement {
  left: string;
  right: string;
  regex: boolean;
}

/** An external converter (internal/convert.Converter). */
export interface Converter {
  name: string;
  patterns: string[];
  command: string;
}

export interface Recent {
  kind: Kind;
  left: string;
  right: string;
  when: string; // RFC 3339
}

export interface FileInfo {
  path: string;
  name: string;
  size: number;
  modTime: string;
  binary: boolean;
  encoding: string;
  bom: boolean;
  lineEnding: string;
  mixedLineEndings: boolean;
  lines: number;
  /** The converter that made this side's text (the side is read-only). */
  converter?: string;
}

/** Row kinds, as diff.RowKind. */
export const KIND = { SAME: 0, CHANGED: 1, LEFT_ONLY: 2, RIGHT_ONLY: 3 } as const;
/** Row flag bits (fourth element of a row). */
export const FLAG_UNIMPORTANT = 1;
/** The row's line is part of a moved block (see DiffData.moves). */
export const FLAG_MOVED = 2;

/** [kind, leftLine, rightLine, flags]; line numbers are 1-based, 0 = filler. */
export type Row = [number, number, number, number];

export interface RowSpans {
  row: number;
  /** [start, end) in UTF-16 code units, as JavaScript strings index. */
  left?: [number, number][];
  right?: [number, number][];
}

/** [startRow, endRow, unimportant 0|1], end exclusive. */
export type Hunk = [number, number, number];

/** An alignment: left lines [first, last] with right lines, 1-based, inclusive. */
export interface AnchorSpec {
  left: [number, number];
  right: [number, number];
}

export interface IsolationSpec {
  side: "left" | "right";
  lines: [number, number];
}

/** Alignments and isolations; later entries are newer. */
export interface ConstraintSet {
  anchors: AnchorSpec[];
  isolations: IsolationSpec[];
}

export interface DiffData {
  rows: Row[];
  spans: RowSpans[];
  hunks: Hunk[];
  identical: boolean;
  algorithm: string;
  diffMillis: number;
  leftDirty: boolean;
  rightDirty: boolean;
  /** The alignments and isolations this diff applied. */
  constraints: ConstraintSet;
  /** Moved blocks: [leftLine, rightLine, count], 1-based. */
  moves: [number, number, number][];
  /** The rule set in effect, and whether it was chosen by hand. */
  fileType: string;
  fileTypeChosen: boolean;
  /** The file type's tab width (0: the settings' width). */
  tabWidth: number;
  replacements: Replacement[];
  /** Something to tell the user, e.g. constraints that were dropped. */
  notice?: string;
}

export interface TextView extends DiffData {
  /** The named session the comparison is bound to (absent when auto-saved). */
  session?: SessionInfo;
  /** The saved view: filter and Minor. */
  filter: string;
  minor: boolean;
  /** Saved bookmarks, by current line numbers. */
  bookmarks: { side: SideName; line: number }[];
  /** Comparison id for later calls; 0 for binary files (not editable). */
  id: number;
  left: FileInfo;
  right: FileInfo;
  leftLines: string[];
  rightLines: string[];
}

export type SideName = "left" | "right";

export interface SaveResult {
  info: FileInfo;
  dirty: boolean;
}

export interface FormatChange extends SaveResult {
  diff: DiffData;
}

/** The "file-changed" event. */
export interface FileChange {
  id: number;
  side: SideName;
  deleted: boolean;
}

export interface LineSpans {
  left: [number, number][];
  right: [number, number][];
}

// --- folder comparisons (internal/fsx, internal/ui/folder.go) ---------------

export type FolderMethod = "quick" | "content" | "rules";

export interface FolderPair {
  left: string;
  right: string;
}

export interface FolderOptions {
  method: FolderMethod;
  timeTolerance: number;
  ignoreHourOffsets: boolean;
  include: string[];
  exclude: string[];
  gitignore: boolean;
  symlinks: "follow" | "target" | "skip";
  caseNames: "auto" | "on" | "off";
  flatten: boolean;
  align: FolderPair[];
}

export type SyncMode = "update-right" | "update-left" | "update-both" | "mirror-right" | "mirror-left";

export interface SyncOptions {
  copyEmptyFolders: boolean;
}

export interface ApplyOptions {
  trash: boolean;
  preserveTimes: boolean;
  preservePerms: boolean;
}

export interface SyncDefaults extends SyncOptions, ApplyOptions {
  mode: SyncMode;
}

export type FolderStatus = "same" | "unimportant" | "different" | "left-only" | "right-only" | "error";

export interface FolderItem {
  /** Slash-separated, relative to that side's root. */
  path: string;
  name: string;
  size: number;
  modTime: string;
  mode: number;
  link?: string;
  err?: string;
}

export interface FolderCounts {
  same: number;
  unimportant: number;
  different: number;
  leftOnly: number;
  rightOnly: number;
  errors: number;
  leftNewer: number;
  rightNewer: number;
}

export interface FolderRow {
  key: string;
  name: string;
  depth: number;
  /** Index after this row's subtree. */
  end: number;
  dir: boolean;
  link?: boolean;
  status: FolderStatus;
  newer?: SideName;
  aligned?: boolean;
  left: FolderItem | null;
  right: FolderItem | null;
  counts?: FolderCounts;
}

export interface FolderView {
  id: number;
  left: string;
  right: string;
  rows: FolderRow[];
  status: FolderStatus;
  /** The folders compared (an archive's extraction folder) and read-only sides. */
  roots: [string, string];
  readOnly: [boolean, boolean];
  totals: FolderCounts;
  caseInsensitive: boolean;
  options: FolderOptions;
  millis: number;
  notice?: string;
}

export interface FolderProgress {
  id: number;
  phase: "scan" | "compare" | "apply";
  done: number;
  total: number;
  path: string;
}

export type ActionKind = "copy" | "delete" | "mkdir" | "rmdir";

export interface FolderAction {
  kind: ActionKind;
  key: string;
  side: SideName | "";
  src?: string;
  dst: string;
  rel: string;
  dir: boolean;
  size: number;
  overwrite: boolean;
  link?: string;
  reason?: string;
}

export interface SyncSkip {
  key: string;
  path: string;
  reason: string;
}

export interface FolderPlan {
  mode?: SyncMode;
  actions: FolderAction[];
  skipped: SyncSkip[];
}

export interface PlanRequest {
  op: "copy" | "copy-to" | "delete" | "sync";
  keys?: string[];
  side?: SideName;
  dest?: string;
  mode?: SyncMode;
  sync?: SyncOptions;
}

export interface Outcome {
  action: FolderAction;
  err?: string;
  note?: string;
}

export interface ApplySummary {
  copied: number;
  bytes: number;
  deleted: number;
  created: number;
  skipped: number;
  errors: number;
}

export interface ApplyResult {
  outcomes: Outcome[];
  summary: ApplySummary;
  log: string;
  view: FolderView;
}

/** The hex view's payload (internal/ui.BinaryView). Data are base64. */
export interface BinaryView {
  left: FileInfo;
  right: FileInfo;
  leftData: string;
  rightData: string;
  truncated: boolean;
  identical: boolean;
  diffBytes: number;
  /** Differing byte runs [start, end). */
  ranges: [number, number][];
}

/** A sync tab's saved choices. */
export interface SyncChoices extends SyncOptions, ApplyOptions {
  mode: SyncMode;
}

/** The result of opening a folder comparison or sync (internal/ui.FolderOpen). */
export interface FolderOpen {
  id: number;
  session?: SessionInfo;
  filter: string;
  sync?: SyncChoices;
  options: FolderOptions;
  notice?: string;
}

// --- table comparisons (internal/table, internal/ui/tables.go) -------------

export interface TableOptions {
  /** "" detects it. */
  delimiter: string;
  header: boolean;
  /** Key columns, as indexes into the result's columns. */
  keys: number[];
  ignoreCase: boolean;
  trimSpace: boolean;
}

export interface TableData {
  header: string[] | null;
  rows: string[][];
  delimiter: string;
}

export interface TableColumn {
  name: string;
  /** Index in each table, or -1 when that table lacks the column. */
  left: number;
  right: number;
}

/** kind: 0 same, 1 changed, 2 left-only, 3 right-only; rows -1 when missing. */
export interface TableRow {
  kind: 0 | 1 | 2 | 3;
  left: number;
  right: number;
  /** Differing columns (indexes into columns). */
  diff?: number[];
}

export interface TableView {
  left: FileInfo;
  right: FileInfo;
  leftData: TableData;
  rightData: TableData;
  result: { columns: TableColumn[]; rows: TableRow[]; duplicateKeys: number };
  options: TableOptions;
  filter: string;
  session?: SessionInfo;
  notice?: string;
  millis: number;
}
