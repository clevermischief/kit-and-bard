// One list's drag to put its rows in order. The row's handle starts it; the rows
// slide to show where the dragged one would land, and the list changes only when it is let
// go. Near the top or bottom of the screen the page scrolls, so a row can cross a long list.
import { clampDrag, dragShifts, dropIndex, type DragLayout } from "./drag-order";

const EDGE = 96, // how close to the edge of the scrolling page starts scrolling it
  SPEED = 12; // pixels scrolled for each frame

function scrollParent(from: HTMLElement): HTMLElement | null {
  for (let el = from.parentElement; el; el = el.parentElement) {
    const flow = getComputedStyle(el).overflowY;
    if ((flow === "auto" || flow === "scroll") && el.scrollHeight > el.clientHeight) return el;
  }
  return document.scrollingElement instanceof HTMLElement ? document.scrollingElement : null;
}

export class RowDrag {
  from = $state(-1); // the row being dragged, -1 for none
  to = $state(-1); // where it would land
  shifts = $state<number[]>([]);
  #layout: DragLayout = { tops: [], heights: [] };
  #gap = 0;
  #startY = 0;
  #lastY = 0;
  #scrollStart = 0;
  #scroller: HTMLElement | null = null;
  #pointer = -1;
  #frame = 0;

  // list is the element whose children are the rows; move takes a row to its new place.
  constructor(
    private readonly list: () => HTMLElement | undefined,
    private readonly move: (from: number, to: number) => void,
  ) {}

  /** How far row i is slid while a drag is under way. */
  shift(i: number): number {
    return this.from < 0 ? 0 : (this.shifts[i] ?? 0);
  }

  start(event: PointerEvent, index: number): void {
    const list = this.list();
    if (!list || this.from >= 0 || (event.pointerType === "mouse" && event.button !== 0)) return;
    const rects = [...list.children].map((el) => el.getBoundingClientRect()),
      first = rects[0],
      second = rects[1];
    if (rects.length < 2 || !first || !second) return;
    this.#layout = { tops: rects.map((r) => r.top), heights: rects.map((r) => r.height) };
    this.#gap = second.top - first.bottom;
    this.#scroller = scrollParent(list);
    this.#scrollStart = this.#scroller?.scrollTop ?? 0;
    this.#startY = this.#lastY = event.clientY;
    this.#pointer = event.pointerId;
    if (event.currentTarget instanceof Element)
      event.currentTarget.setPointerCapture(this.#pointer);
    event.preventDefault();
    this.shifts = rects.map(() => 0);
    this.from = this.to = index;
    this.#frame = requestAnimationFrame(this.#edge);
  }

  moved(event: PointerEvent): void {
    if (this.from < 0 || event.pointerId !== this.#pointer) return;
    this.#lastY = event.clientY;
    this.#place();
  }

  /** Ends the drag. Letting go moves the row; a cancelled touch leaves the list as it was. */
  end(event: PointerEvent, drop: boolean): void {
    if (this.from < 0 || event.pointerId !== this.#pointer) return;
    cancelAnimationFrame(this.#frame);
    const from = this.from,
      to = this.to;
    this.from = this.to = this.#pointer = -1;
    this.shifts = [];
    if (drop && to !== from) this.move(from, to);
  }

  #place(): void {
    const scrolled = (this.#scroller?.scrollTop ?? 0) - this.#scrollStart,
      dy = clampDrag(this.#layout, this.from, this.#lastY - this.#startY + scrolled);
    this.to = dropIndex(this.#layout, this.from, dy);
    this.shifts = dragShifts(this.#layout, this.from, this.to, dy, this.#gap);
  }

  // Scrolls the page while the finger rests near its top or bottom edge.
  #edge = (): void => {
    if (this.from < 0) return;
    const scroller = this.#scroller;
    if (scroller) {
      const box = scroller.getBoundingClientRect(),
        before = scroller.scrollTop;
      if (this.#lastY < box.top + EDGE) scroller.scrollTop -= SPEED;
      else if (this.#lastY > Math.min(box.bottom, innerHeight) - EDGE) scroller.scrollTop += SPEED;
      if (scroller.scrollTop !== before) this.#place();
    }
    this.#frame = requestAnimationFrame(this.#edge);
  };
}
