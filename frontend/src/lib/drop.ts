// Routes files dropped on the window to the drop zone under the pointer.
//
// A zone is an element with data-drop="<key>" (and the CSS property
// --wails-drop-target: drop, so Wails highlights it while dragging). Zones
// register a handler for their key; a drop outside every zone goes to the
// "app" handler.

type Handler = (paths: string[]) => void;

const zones = new Map<string, Handler>();

/** Registers a handler for a zone key; returns a function that removes it. */
export function dropZone(key: string, handler: Handler): () => void {
  zones.set(key, handler);
  return () => {
    if (zones.get(key) === handler) zones.delete(key);
  };
}

export function dispatchDrop(x: number, y: number, paths: string[]): void {
  if (paths.length === 0) return;
  const el = document.elementFromPoint(x, y)?.closest<HTMLElement>("[data-drop]");
  const handler = (el?.dataset.drop && zones.get(el.dataset.drop)) || zones.get("app");
  handler?.(paths);
}
