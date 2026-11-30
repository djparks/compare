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

export interface TextView {
  left: FileInfo;
  right: FileInfo;
  leftLines: string[];
  rightLines: string[];
  rows: Row[];
  spans: RowSpans[];
  /** [startRow, endRow, unimportant 0|1], end exclusive. */
  hunks: [number, number, number][];
  identical: boolean;
  algorithm: string;
  diffMillis: number;
}
