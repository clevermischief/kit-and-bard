// The volume picker's slip guard. On a touch screen a tap can be a thumb slip while
// scrolling, so a rise of more than SAFE_RISE steps needs a second tap on the same level. A
// mouse click is deliberate, so on a computer any level is set at once.

/** Up to this many steps higher is set at once, even from a touch. */
export const SAFE_RISE = 4;
/** How long a level waits for its second tap. */
export const CONFIRM_MS = 5000;

/**
 * Whether this click came from a touch. The browser names the pointer on a click; when it does
 * not (a keyboard, or an older browser), the device's main pointer decides.
 */
export function touchTap(event: MouseEvent, coarse: boolean): boolean {
  const kind =
    "pointerType" in event && typeof event.pointerType === "string" ? event.pointerType : "";
  if (kind === "mouse") return false;
  if (kind === "touch" || kind === "pen") return true;
  return coarse;
}

/** Whether a tap on level must wait for a second tap before it is sent. */
export function needsSecondTap(
  level: number,
  current: number,
  armed: number | null,
  touch: boolean,
): boolean {
  return touch && level > current + SAFE_RISE && armed !== level;
}
