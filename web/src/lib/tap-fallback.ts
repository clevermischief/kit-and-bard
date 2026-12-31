// Taps for kiosk browsers that never send a click. WPE WebKit in Cog on a Raspberry
// Pi touch screen sends a finger as mouse down and up, but no click follows, so no button
// on the jukebox page answered. When a press and release land on the same control, barely
// moving, and the browser's own click has not come shortly after, the page clicks it
// itself. A browser that does send its click is left alone, so nothing is pressed twice.

/** How far a finger may wander and still tap; drag scrolling starts beyond it. */
export const TAP_SLOP = 14;
const WAIT_MS = 120;
const CONTROLS = "button, a[href], input, select, textarea, label, summary, [role='button']";

interface Press {
  id: number;
  x: number;
  y: number;
  target: Element;
  moved: number;
}

/** The control a tap on target means: a button or link around it, or a dialog's backdrop. */
export function tapControl(target: Element): Element | null {
  if (target instanceof HTMLDialogElement) return target;
  return target.closest(CONTROLS);
}

export function installTapFallback(doc: Document): () => void {
  let press: Press | null = null;
  let clicked = 0;
  const down = (event: PointerEvent) => {
    press =
      event.button === 0 && event.isPrimary && event.target instanceof Element
        ? {
            id: event.pointerId,
            x: event.clientX,
            y: event.clientY,
            target: event.target,
            moved: 0,
          }
        : null;
  };
  const move = (event: PointerEvent) => {
    if (press && event.pointerId === press.id)
      press.moved = Math.max(
        press.moved,
        Math.hypot(event.clientX - press.x, event.clientY - press.y),
      );
  };
  const up = (event: PointerEvent) => {
    const started = press;
    press = null;
    if (
      !started ||
      event.pointerId !== started.id ||
      Math.max(started.moved, Math.hypot(event.clientX - started.x, event.clientY - started.y)) >=
        TAP_SLOP
    )
      return;
    const control = tapControl(started.target);
    const landed = doc.elementFromPoint(event.clientX, event.clientY);
    if (
      !control ||
      !landed ||
      !(control === landed || control.contains(landed)) ||
      (control as HTMLButtonElement).disabled
    )
      return;
    const at = performance.now();
    setTimeout(() => {
      if (clicked < at && control.isConnected) (control as HTMLElement).click();
    }, WAIT_MS);
  };
  const click = (event: MouseEvent) => {
    if (event.isTrusted) clicked = performance.now();
  };
  doc.addEventListener("pointerdown", down, true);
  doc.addEventListener("pointermove", move, true);
  doc.addEventListener("pointerup", up, true);
  doc.addEventListener("click", click, true);
  return () => {
    doc.removeEventListener("pointerdown", down, true);
    doc.removeEventListener("pointermove", move, true);
    doc.removeEventListener("pointerup", up, true);
    doc.removeEventListener("click", click, true);
  };
}
