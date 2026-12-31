// Putting a list in order by dragging one row: arithmetic only. Rows are measured
// once when the drag starts; nothing moves in the page until the row is let go, so the rows
// are shown in their new places by sliding them.

/** Where each row was when the drag began, top to bottom, in pixels. */
export interface DragLayout {
  tops: number[];
  heights: number[];
}

const at = (values: number[], i: number): number => values[i] ?? 0;
const middle = (layout: DragLayout, i: number): number =>
  at(layout.tops, i) + at(layout.heights, i) / 2;

/** How far the dragged row may go: no higher than the first row, no lower than the last. */
export function clampDrag(layout: DragLayout, from: number, dy: number): number {
  const last = layout.tops.length - 1;
  const up = at(layout.tops, 0) - at(layout.tops, from),
    down =
      at(layout.tops, last) +
      at(layout.heights, last) -
      at(layout.tops, from) -
      at(layout.heights, from);
  return Math.min(Math.max(dy, up), down);
}

/** The place a row dragged dy pixels would take: it passes a neighbour once its leading edge
 *  is beyond that neighbour's middle. The edge, not the row's own middle, so that a row held
 *  at the top or bottom of the list, where clampDrag stops it, takes the first or last place. */
export function dropIndex(layout: DragLayout, from: number, dy: number): number {
  const top = at(layout.tops, from) + dy,
    bottom = top + at(layout.heights, from);
  let to = from;
  // Only the rows on the side it is dragged to are asked: a tall row's top edge stays above
  // its own middle however far down it goes.
  if (dy > 0) while (to < layout.tops.length - 1 && bottom > middle(layout, to + 1)) to++;
  if (dy < 0) while (to > 0 && top < middle(layout, to - 1)) to--;
  return to;
}

/** How far each row slides to show the order a drop would give. The dragged row follows the
 *  finger; the rows it has passed step aside by its height and the gap between rows. */
export function dragShifts(
  layout: DragLayout,
  from: number,
  to: number,
  dy: number,
  gap: number,
): number[] {
  const step = at(layout.heights, from) + gap;
  return layout.tops.map((_, i) => {
    if (i === from) return dy;
    if (from < to && i > from && i <= to) return -step;
    if (to < from && i >= to && i < from) return step;
    return 0;
  });
}

/** The moves of one place each that take a row from one position to another. */
export function moveSteps(from: number, to: number): { index: number; by: -1 | 1 }[] {
  const by = to > from ? 1 : -1,
    steps: { index: number; by: -1 | 1 }[] = [];
  for (let index = from; index !== to; index += by) steps.push({ index, by });
  return steps;
}
