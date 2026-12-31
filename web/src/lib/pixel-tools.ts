// Pixel Lab's tools: pencil, eraser, flood fill and eyedropper, on the active layer.
// Each changes pixels in place and says whether anything changed, so a stroke that changed
// nothing leaves no undo step.
import {
  CLEAR,
  activeLayer,
  flatten,
  getPixel,
  inside,
  sameColour,
  setPixel,
  type PixelDoc,
  type Rgba,
} from "./pixel-doc";

export const TOOLS = ["pencil", "eraser", "fill", "eyedropper"] as const;
export type Tool = (typeof TOOLS)[number];

export type Cell = readonly [number, number];

/** The cells on a straight line from a to b, both ends included, so a fast stroke has no gaps. */
export function line(a: Cell, b: Cell): Cell[] {
  const cells: Cell[] = [];
  let [x, y] = a;
  const dx = Math.abs(b[0] - x),
    dy = -Math.abs(b[1] - y);
  const sx = x < b[0] ? 1 : -1,
    sy = y < b[1] ? 1 : -1;
  let err = dx + dy;
  for (;;) {
    cells.push([x, y]);
    if (x === b[0] && y === b[1]) return cells;
    const e2 = 2 * err;
    if (e2 >= dy) {
      err += dy;
      x += sx;
    }
    if (e2 <= dx) {
      err += dx;
      y += sy;
    }
  }
}

/** Paints cells with a colour (the eraser paints CLEAR). */
export function paint(doc: PixelDoc, cells: readonly Cell[], colour: Rgba): boolean {
  const { px } = activeLayer(doc);
  let changed = false;
  for (const [x, y] of cells) {
    if (inside(doc, x, y)) changed = setPixel(px, doc.side, x, y, colour) || changed;
  }
  return changed;
}

export function erase(doc: PixelDoc, cells: readonly Cell[]): boolean {
  return paint(doc, cells, CLEAR);
}

/** Fills the four-way connected area of exactly the colour at (x, y). */
export function fill(doc: PixelDoc, x: number, y: number, colour: Rgba): boolean {
  if (!inside(doc, x, y)) return false;
  const { px } = activeLayer(doc);
  const from = getPixel(px, doc.side, x, y);
  const to: Rgba = colour[3] === 0 ? CLEAR : colour;
  if (sameColour(from, to)) return false;
  const todo: Cell[] = [[x, y]];
  for (let cell = todo.pop(); cell; cell = todo.pop()) {
    const [cx, cy] = cell;
    if (!inside(doc, cx, cy) || !sameColour(getPixel(px, doc.side, cx, cy), from)) continue;
    setPixel(px, doc.side, cx, cy, to);
    todo.push([cx + 1, cy], [cx - 1, cy], [cx, cy + 1], [cx, cy - 1]);
  }
  return true;
}

/** The colour the icon shows at (x, y), all layers together; undefined outside. */
export function pick(doc: PixelDoc, x: number, y: number): Rgba | undefined {
  return inside(doc, x, y) ? getPixel(flatten(doc), doc.side, x, y) : undefined;
}
