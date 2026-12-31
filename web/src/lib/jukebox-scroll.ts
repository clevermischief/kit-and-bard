// The jukebox's up and down arrows. A turn moves a whole screen and lands on a
// row's top edge: down brings the first row that was not fully shown to the top, up brings
// back the rows above so the old top row ends at the bottom. An arrow greys out when there
// is nothing more that way, and rests a moment after each press so a quick second tap does
// not skip a screen.

/** How long an arrow rests after a press, in milliseconds; the scroll itself takes less. */
export const ARROW_REST_MS = 700;

/** A row of tiles, in the scrolling area's own coordinates (0 is the top of its content). */
export interface Row {
  top: number;
  bottom: number;
}

/** Where the area is: how far it is scrolled, how tall it shows, and how far it can go. */
export interface View {
  top: number;
  height: number;
  max: number;
}

/** Groups items into rows by their top edge (items in one row share it, give or take 2 px). */
export function rowsOf(items: readonly Row[]): Row[] {
  const rows: Row[] = [];
  for (const item of [...items].sort((a, b) => a.top - b.top)) {
    const last = rows.at(-1);
    if (last && Math.abs(item.top - last.top) <= 2)
      last.bottom = Math.max(last.bottom, item.bottom);
    else rows.push({ ...item });
  }
  return rows;
}

const clamp = (value: number, view: View) => Math.round(Math.min(view.max, Math.max(0, value)));

/**
 * Where a turn lands. `gap` is left above the row it lands on, so a highlighted cover's ring
 * still shows. A row taller than the area is passed a screen at a time.
 */
export function turnTarget(rows: readonly Row[], view: View, direction: 1 | -1, gap = 8): number {
  const edge = 1;
  if (direction > 0) {
    const next = rows.find((row) => row.bottom > view.top + view.height + edge);
    if (!next) return view.max;
    const target = next.top - gap;
    return clamp(target <= view.top + edge ? view.top + view.height : target, view);
  }
  const first = rows.findIndex((row) => row.top >= view.top - edge);
  const anchor = first < 0 ? view.top + view.height : (rows[first]?.top ?? 0);
  // The highest row whose top still lets every row from it down to the anchor show at once.
  const fits = rows.filter(
    (row, index) => (first < 0 || index < first) && anchor - row.top + gap <= view.height,
  );
  const highest = fits[0];
  if (!highest) return clamp(view.top - view.height, view);
  return clamp(highest === rows[0] ? 0 : highest.top - gap, view);
}

/** Whether there is anything more up or down. The end is only the end once every tile is in. */
export function scrollEnds(view: View, complete: boolean): { start: boolean; end: boolean } {
  return { start: view.top <= 1, end: complete && view.top >= view.max - 1 };
}

/** The rows of a scrolling list, measured from its items. */
export function measureRows(area: HTMLElement, items: Iterable<Element>): Row[] {
  const box = area.getBoundingClientRect();
  const found: Row[] = [];
  for (const item of items) {
    const rect = item.getBoundingClientRect();
    if (rect.height === 0) continue;
    found.push({
      top: rect.top - box.top + area.scrollTop,
      bottom: rect.bottom - box.top + area.scrollTop,
    });
  }
  return rowsOf(found);
}

export function viewOf(area: HTMLElement): View {
  return {
    top: area.scrollTop,
    height: area.clientHeight,
    max: Math.max(0, area.scrollHeight - area.clientHeight),
  };
}

/** Scrolls to a turn's target, gliding unless the screen asks for less motion. */
export function glideTo(area: HTMLElement, top: number): void {
  const still = globalThis.matchMedia?.("(prefers-reduced-motion: reduce)").matches ?? false;
  area.scrollTo({ top, behavior: still ? "auto" : "smooth" });
}

/**
 * Starts loading the covers within a screen and a half below the area's view and half a
 * screen above, which a slow kiosk's own lazy loading reaches too late for a child's swipe.
 */
export function warmCovers(area: HTMLElement, top = area.scrollTop): void {
  const box = area.getBoundingClientRect();
  const from = top - area.clientHeight / 2,
    to = top + area.clientHeight * 2.5;
  for (const image of area.querySelectorAll<HTMLImageElement>("img[loading='lazy']")) {
    const at = image.getBoundingClientRect().top - box.top + area.scrollTop;
    if (at >= from && at <= to) image.loading = "eager";
  }
}
