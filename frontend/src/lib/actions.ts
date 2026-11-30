// Svelte actions.

/**
 * Keeps a text input scrolled to the end of its value (the file name of a
 * long path) whenever it isn't being edited. Re-applies when the input
 * becomes visible, e.g. when its tab is shown.
 */
export function showEnd(node: HTMLInputElement, _value: string) {
  const apply = () => {
    if (document.activeElement !== node) node.scrollLeft = node.scrollWidth;
  };
  // Deferred a frame: when a hidden input is shown again, the browser resets
  // its scroll position after the resize callback runs.
  const ro = new ResizeObserver(() => requestAnimationFrame(apply));
  ro.observe(node);
  node.addEventListener("blur", apply);
  requestAnimationFrame(apply);
  return {
    update() {
      requestAnimationFrame(apply);
    },
    destroy() {
      ro.disconnect();
      node.removeEventListener("blur", apply);
    },
  };
}
