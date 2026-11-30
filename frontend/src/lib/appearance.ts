import { lineHeightFor } from "./align";
import type { Settings } from "./types";

const MONO = 'ui-monospace, "SF Mono", Menlo, Consolas, "Liberation Mono", monospace';
const UI = '-apple-system, BlinkMacSystemFont, "Segoe UI", system-ui, sans-serif';

/** Applies theme and font settings to the document. */
export function applyAppearance(s: Settings): void {
  const root = document.documentElement;
  if (s.theme === "system") delete root.dataset.theme;
  else root.dataset.theme = s.theme;
  if (s.palette === "colorblind") root.dataset.palette = "colorblind";
  else delete root.dataset.palette;
  root.style.setProperty("--code-font", s.fontFamily.trim() || MONO);
  root.style.setProperty("--code-size", `${s.fontSize}px`);
  root.style.setProperty("--line-h", `${lineHeightFor(s.fontSize)}px`);
  root.style.setProperty("--ui-font", s.uiFontFamily?.trim() || UI);
  root.style.setProperty("--ui-size", `${s.uiFontSize || 13}px`);
}
