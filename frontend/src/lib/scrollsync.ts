// Synced scrolling between two panes.
//
// Programmatic scrolls record the position the browser actually applied
// (after clamping). The scroll event that position causes is recognized by
// value and ignored, so it can't echo back and undo a newer jump. A
// time-based guard isn't enough: the echo can arrive a frame later (found in
// the Phase 0 spike by pressing F8 repeatedly).

const expected = new WeakMap<HTMLElement, { top: number; left: number }>();

export function setScroll(el: HTMLElement, top: number, left: number): void {
  if (Math.abs(el.scrollTop - top) < 1 && Math.abs(el.scrollLeft - left) < 1) return; // no event will fire
  el.scrollTop = top;
  el.scrollLeft = left;
  expected.set(el, { top: el.scrollTop, left: el.scrollLeft });
}

/**
 * Where dst should scroll to follow src. Without word wrap every row has the
 * same height in both panes, so it's the same position; with wrap the
 * position is mapped through the row at the top.
 */
export type ScrollMap = (src: HTMLElement, dst: HTMLElement) => { top: number; left: number };

export const samePosition: ScrollMap = (src) => ({ top: src.scrollTop, left: src.scrollLeft });

/** Keeps a and b scrolled together; returns a function that stops it. */
export function syncScroll(a: HTMLElement, b: HTMLElement, map: () => ScrollMap = () => samePosition): () => void {
  const follow = (src: HTMLElement, dst: HTMLElement) => () => {
    const exp = expected.get(src);
    if (exp) {
      expected.delete(src);
      if (Math.abs(src.scrollTop - exp.top) < 1 && Math.abs(src.scrollLeft - exp.left) < 1) return; // our own echo
    }
    const to = map()(src, dst);
    setScroll(dst, to.top, to.left);
  };
  const fa = follow(a, b);
  const fb = follow(b, a);
  a.addEventListener("scroll", fa, { passive: true });
  b.addEventListener("scroll", fb, { passive: true });
  return () => {
    a.removeEventListener("scroll", fa);
    b.removeEventListener("scroll", fb);
  };
}
