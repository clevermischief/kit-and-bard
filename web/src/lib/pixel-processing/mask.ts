import type { Picture } from "../pixel-resample";
import { distance, pixelLab } from "./colour";

export interface Point {
  x: number;
  y: number;
}
export interface Brush {
  from: Point;
  to: Point;
  radius: number;
  restore: boolean;
}

/** The investigation core deliberately caps work to a 256-pixel long side. */
export function validate(src: Picture): void {
  if (
    !Number.isInteger(src.width) ||
    !Number.isInteger(src.height) ||
    src.width < 1 ||
    src.height < 1 ||
    Math.max(src.width, src.height) > 256 ||
    src.data.length !== src.width * src.height * 4
  ) {
    throw new Error("invalid working picture");
  }
}

export function validateMask(src: Picture, mask: Uint8Array): void {
  validate(src);
  if (mask.length !== src.width * src.height) throw new Error("invalid mask");
}

export function fullMask(src: Picture): Uint8Array {
  validate(src);
  return new Uint8Array(src.width * src.height).fill(255);
}

function index(src: Picture, point: Point): number {
  if (
    !Number.isInteger(point.x) ||
    !Number.isInteger(point.y) ||
    point.x < 0 ||
    point.y < 0 ||
    point.x >= src.width ||
    point.y >= src.height
  )
    throw new Error("invalid point");
  return point.y * src.width + point.x;
}

/** Match against the original seed, never the previous neighbour (avoids gradient creep). */
export function removeConnected(
  src: Picture,
  mask: Uint8Array,
  seed: Point,
  tolerance: number,
): Uint8Array {
  validateMask(src, mask);
  if (!Number.isFinite(tolerance) || tolerance < 0 || tolerance > 100)
    throw new Error("invalid tolerance");
  const start = index(src, seed),
    at = start * 4;
  const reference = pixelLab(src.data, at);
  const seen = new Uint8Array(mask.length),
    queue = new Int32Array(mask.length),
    out = mask.slice();
  queue[0] = start;
  seen[start] = 1;
  let head = 0,
    tail = 1;
  const enqueue = (i: number) => {
    if (!seen[i]) {
      seen[i] = 1;
      queue[tail++] = i;
    }
  };
  while (head < tail) {
    const p = queue[head++] ?? 0,
      i = p * 4;
    const colour = pixelLab(src.data, i);
    if ((src.data[i + 3] ?? 0) > 0 && distance(colour, reference) > (tolerance / 100) ** 2)
      continue;
    out[p] = 0;
    if (p % src.width > 0) enqueue(p - 1);
    if (p % src.width < src.width - 1) enqueue(p + 1);
    if (p >= src.width) enqueue(p - src.width);
    if (p < mask.length - src.width) enqueue(p + src.width);
  }
  return out;
}

/** A gapless capsule along a stroke; restore recovers original coverage, not invented pixels. */
export function brushMask(src: Picture, mask: Uint8Array, brush: Brush): Uint8Array {
  validateMask(src, mask);
  index(src, brush.from);
  index(src, brush.to);
  if (!Number.isFinite(brush.radius) || brush.radius < 1 || brush.radius > 64)
    throw new Error("invalid brush");
  const out = mask.slice(),
    { from: a, to: b, radius: r } = brush;
  const vx = b.x - a.x,
    vy = b.y - a.y,
    length = vx * vx + vy * vy;
  for (
    let y = Math.max(0, Math.floor(Math.min(a.y, b.y) - r));
    y <= Math.min(src.height - 1, Math.ceil(Math.max(a.y, b.y) + r));
    y++
  ) {
    for (
      let x = Math.max(0, Math.floor(Math.min(a.x, b.x) - r));
      x <= Math.min(src.width - 1, Math.ceil(Math.max(a.x, b.x) + r));
      x++
    ) {
      const t = length ? Math.max(0, Math.min(1, ((x - a.x) * vx + (y - a.y) * vy) / length)) : 0;
      if ((x - a.x - t * vx) ** 2 + (y - a.y - t * vy) ** 2 <= r * r)
        out[y * src.width + x] = brush.restore ? 255 : 0;
    }
  }
  return out;
}

export function applyMask(src: Picture, mask: Uint8Array): Picture {
  validateMask(src, mask);
  const data = src.data.slice();
  mask.forEach((coverage, p) => {
    const i = p * 4,
      alpha = Math.round(((data[i + 3] ?? 0) * coverage) / 255);
    if (alpha === 0) data.fill(0, i, i + 4);
    else data[i + 3] = alpha;
  });
  return { width: src.width, height: src.height, data };
}
