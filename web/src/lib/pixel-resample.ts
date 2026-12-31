// Shrinking a picture to an icon. Each icon pixel is the area average of the source
// pixels under it, with colour weighted by alpha so transparent pixels never darken an edge.
// Go's GIF conversion follows the same rules, checked against pixel-resample.golden.json:
// float64 arithmetic in this order, then rounding half up.
import { ICON_SIDE } from "./pixel-doc";

/** A decoded picture: width × height non-premultiplied RGBA, as in ImageData. */
export interface Picture {
  readonly width: number;
  readonly height: number;
  readonly data: Uint8ClampedArray;
}

export const FITS = ["box", "contain", "crop", "stretch"] as const;
export type Fit = (typeof FITS)[number];

/** The square window, in the picture's pixels. */
export interface Square {
  x: number;
  y: number;
  size: number;
}

/** Where a fit takes the picture from and puts it in the icon, in icon pixels. */
export interface Area {
  sx: number;
  sy: number;
  sw: number;
  sh: number; // source rectangle, may be fractional
  ox: number;
  oy: number;
  dw: number;
  dh: number; // where it lands in the icon
}

/** The icon from a picture: the square window for "box", otherwise the whole picture. */
export function shrink(
  src: Picture,
  fit: Fit,
  square?: Square,
  side = ICON_SIDE,
): Uint8ClampedArray {
  if (src.width < 1 || src.height < 1 || src.data.length !== src.width * src.height * 4)
    throw new Error("not a picture");
  const out = new Uint8ClampedArray(side * side * 4);
  averageInto(src, out, side, placement(src, fit, square, side));
  return out;
}

/** The part of the picture a fit uses and where it lands; the trace underlay follows it. */
export function placement(src: Picture, fit: Fit, square?: Square, side = ICON_SIDE): Area {
  return area(src, fit, side, square);
}

function area(src: Picture, fit: Fit, side: number, square?: Square): Area {
  const { width: w, height: h } = src;
  const whole = { ox: 0, oy: 0, dw: side, dh: side };
  switch (fit) {
    case "box": {
      const s = clampSquare(src, square);
      return { sx: s.x, sy: s.y, sw: s.size, sh: s.size, ...whole };
    }
    case "stretch":
      return { sx: 0, sy: 0, sw: w, sh: h, ...whole };
    case "crop": {
      const s = Math.min(w, h);
      return { sx: (w - s) / 2, sy: (h - s) / 2, sw: s, sh: s, ...whole };
    }
    case "contain": {
      const dw = w >= h ? side : Math.max(1, Math.round((w * side) / h));
      const dh = h >= w ? side : Math.max(1, Math.round((h * side) / w));
      return {
        sx: 0,
        sy: 0,
        sw: w,
        sh: h,
        ox: Math.floor((side - dw) / 2),
        oy: Math.floor((side - dh) / 2),
        dw,
        dh,
      };
    }
  }
}

/** The square window kept inside the picture, in whole pixels; the whole centre square if none. */
export function clampSquare(src: Picture, square?: Square): Square {
  const most = Math.min(src.width, src.height);
  if (!square)
    return {
      x: Math.floor((src.width - most) / 2),
      y: Math.floor((src.height - most) / 2),
      size: most,
    };
  const x = Math.min(Math.max(0, Math.round(square.x)), src.width - 1);
  const y = Math.min(Math.max(0, Math.round(square.y)), src.height - 1);
  const size = Math.max(1, Math.min(Math.round(square.size), src.width - x, src.height - y));
  return { x, y, size };
}

function averageInto(src: Picture, out: Uint8ClampedArray, side: number, a: Area): void {
  for (let dy = 0; dy < a.dh; dy++) {
    const y0 = a.sy + (dy * a.sh) / a.dh,
      y1 = a.sy + ((dy + 1) * a.sh) / a.dh;
    for (let dx = 0; dx < a.dw; dx++) {
      const x0 = a.sx + (dx * a.sw) / a.dw,
        x1 = a.sx + ((dx + 1) * a.sw) / a.dw;
      out.set(average(src, x0, x1, y0, y1), ((a.oy + dy) * side + a.ox + dx) * 4);
    }
  }
}

/** The area average of the source rectangle [x0, x1) × [y0, y1). */
function average(
  src: Picture,
  x0: number,
  x1: number,
  y0: number,
  y1: number,
): [number, number, number, number] {
  let weight = 0,
    alpha = 0,
    r = 0,
    g = 0,
    b = 0;
  for (let iy = Math.floor(y0); iy < Math.ceil(y1); iy++) {
    const wy = Math.min(y1, iy + 1) - Math.max(y0, iy);
    for (let ix = Math.floor(x0); ix < Math.ceil(x1); ix++) {
      const w = (Math.min(x1, ix + 1) - Math.max(x0, ix)) * wy;
      const i = (iy * src.width + ix) * 4;
      const wa = w * (src.data[i + 3] ?? 0);
      weight += w;
      alpha += wa;
      r += wa * (src.data[i] ?? 0);
      g += wa * (src.data[i + 1] ?? 0);
      b += wa * (src.data[i + 2] ?? 0);
    }
  }
  const a = weight > 0 ? Math.round(alpha / weight) : 0;
  if (a === 0) return [0, 0, 0, 0];
  return [Math.round(r / alpha), Math.round(g / alpha), Math.round(b / alpha), a];
}
