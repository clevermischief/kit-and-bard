// Drag to scroll for the jukebox's scrolling areas. Some kiosk browsers and Raspberry Pi
// touch screens deliver a finger as a mouse, which taps but never scrolls; a finger that
// arrives as a real touch is left to the browser's own scrolling. A drag past a few pixels
// scrolls the area and swallows the click that would otherwise play what it ended on.

import { TAP_SLOP as SLOP } from "./tap-fallback";

export function dragScroll(node: HTMLElement): { destroy(): void } {
  let pointer = -1,
    startY = 0,
    startTop = 0,
    dragging = false;

  function down(event: PointerEvent) {
    if (event.pointerType === "touch" || event.button !== 0) return;
    pointer = event.pointerId;
    startY = event.clientY;
    startTop = node.scrollTop;
    dragging = false;
  }
  function move(event: PointerEvent) {
    if (event.pointerId !== pointer) return;
    const moved = event.clientY - startY;
    if (!dragging && Math.abs(moved) < SLOP) return;
    if (!dragging) {
      dragging = true;
      try {
        node.setPointerCapture(pointer);
      } catch {
        /* the pointer already ended */
      }
    }
    node.scrollTop = startTop - moved;
    event.preventDefault();
  }
  function up(event: PointerEvent) {
    if (event.pointerId !== pointer) return;
    pointer = -1;
    if (!dragging) return;
    dragging = false;
    // The click that follows a drag is not a tap.
    const swallow = (click: Event) => {
      click.stopPropagation();
      click.preventDefault();
    };
    node.addEventListener("click", swallow, { capture: true, once: true });
    setTimeout(() => node.removeEventListener("click", swallow, { capture: true }), 0);
  }

  node.addEventListener("pointerdown", down);
  node.addEventListener("pointermove", move);
  node.addEventListener("pointerup", up);
  node.addEventListener("pointercancel", up);
  return {
    destroy() {
      node.removeEventListener("pointerdown", down);
      node.removeEventListener("pointermove", move);
      node.removeEventListener("pointerup", up);
      node.removeEventListener("pointercancel", up);
    },
  };
}
