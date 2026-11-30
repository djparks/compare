/** "3 min ago", "yesterday", or a date, relative to now. */
export function relativeTime(iso: string, now = new Date()): string {
  const then = new Date(iso);
  const sec = Math.round((now.getTime() - then.getTime()) / 1000);
  if (Number.isNaN(sec)) return "";
  if (sec < 60) return "just now";
  const min = Math.round(sec / 60);
  if (min < 60) return `${min} min ago`;
  const hours = Math.round(min / 60);
  if (hours < 24) return `${hours} h ago`;
  const days = Math.round(hours / 24);
  if (days === 1) return "yesterday";
  if (days < 7) return `${days} days ago`;
  return then.toLocaleDateString();
}

/** "512 B", "1.2 KB", "3.4 MB" (1 KB = 1024 B). */
export function formatSize(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`;
  const units = ["KB", "MB", "GB", "TB"];
  let v = bytes / 1024;
  let i = 0;
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024;
    i++;
  }
  return `${v < 10 ? v.toFixed(1) : Math.round(v)} ${units[i]}`;
}

/** The folder part of a path ("" for a bare name). */
export function dirName(p: string): string {
  const trimmed = p.replace(/[\\/]+$/, "");
  const i = Math.max(trimmed.lastIndexOf("/"), trimmed.lastIndexOf("\\"));
  return i <= 0 ? (i === 0 ? trimmed[0]! : "") : trimmed.slice(0, i);
}

/**
 * Shortens a path to at most max characters by dropping leading folders:
 * "/Users/me/projects/app/src" -> "…/app/src". The last folder is always
 * kept, even if it alone is longer than max.
 */
export function shortenPath(p: string, max = 48): string {
  if (p.length <= max) return p;
  const sep = p.includes("\\") && !p.includes("/") ? "\\" : "/";
  const parts = p.split(/[\\/]/).filter(Boolean);
  let out = parts.pop() ?? p;
  while (parts.length > 0 && out.length + parts[parts.length - 1]!.length + 3 <= max) {
    out = parts.pop() + sep + out;
  }
  return `…${sep}${out}`;
}

/** A file time as "2026-11-29 14:05" in local time ("" for none). */
export function formatDateTime(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime()) || d.getFullYear() < 1900) return "";
  const p = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}`;
}
