import { shrink, type Picture } from "../pixel-resample";
import { validate } from "./mask";

export interface Bounds {
  x: number;
  y: number;
  width: number;
  height: number;
}

/** Includes disconnected retained details. No component is silently discarded. */
export function subjectBounds(src: Picture): Bounds | undefined {
  validate(src);
  let left = src.width,
    top = src.height,
    right = -1,
    bottom = -1;
  for (let y = 0; y < src.height; y++) {
    for (let x = 0; x < src.width; x++) {
      if ((src.data[(y * src.width + x) * 4 + 3] ?? 0) === 0) continue;
      left = Math.min(left, x);
      right = Math.max(right, x);
      top = Math.min(top, y);
      bottom = Math.max(bottom, y);
    }
  }
  return right < 0
    ? undefined
    : { x: left, y: top, width: right - left + 1, height: bottom - top + 1 };
}

export function cropBounds(src: Picture, bounds: Bounds): Picture {
  validate(src);
  const { x, y, width, height } = bounds;
  if (
    ![x, y, width, height].every(Number.isInteger) ||
    x < 0 ||
    y < 0 ||
    width < 1 ||
    height < 1 ||
    x + width > src.width ||
    y + height > src.height
  )
    throw new Error("invalid bounds");
  const data = new Uint8ClampedArray(width * height * 4);
  for (let row = 0; row < height; row++) {
    const i = ((y + row) * src.width + x) * 4;
    data.set(src.data.subarray(i, i + width * 4), row * width * 4);
  }
  return { width, height, data };
}

/** Fixed bounds may be the union across animation frames to prevent framing jitter. */
export function fitSubject(
  src: Picture,
  padding = 1,
  bounds = subjectBounds(src),
): Uint8ClampedArray {
  validate(src);
  if (!Number.isInteger(padding) || padding < 0 || padding > 6) throw new Error("invalid padding");
  const out = new Uint8ClampedArray(16 * 16 * 4);
  if (!bounds) return out;
  const side = 16 - padding * 2;
  const small = shrink(cropBounds(src, bounds), "contain", undefined, side);
  for (let y = 0; y < side; y++)
    out.set(small.subarray(y * side * 4, (y + 1) * side * 4), ((y + padding) * 16 + padding) * 4);
  return out;
}
