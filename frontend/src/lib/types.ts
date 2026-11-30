// Types mirroring the Go structs the backend returns (internal/ui,
// internal/settings, internal/rules). Keep field names in sync with their
// json tags.

export type Kind = "text" | "folder";

export interface TabSpec {
  kind: Kind;
  left: string;
  right: string;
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
}

/** Row kinds, as diff.RowKind. */
export const KIND = { SAME: 0, CHANGED: 1, LEFT_ONLY: 2, RIGHT_ONLY: 3 } as const;
/** Row flag bits (fourth element of a row). */
export const FLAG_UNIMPORTANT = 1;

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
  /** Something to tell the user, e.g. constraints that were dropped. */
  notice?: string;
}

export interface TextView extends DiffData {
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
