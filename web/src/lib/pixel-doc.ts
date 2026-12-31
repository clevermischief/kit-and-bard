// Pixel Lab's drawing: a square of non-premultiplied RGBA pixels in a list of layers.
// Community 1.0 always has exactly one layer; the list is there so the 1.1 layer stack
// adds a panel, not a new model. Fully transparent pixels are always (0,0,0,0), so the
// same drawing always gives the same file and the same Yoto media ID.

/** The icon size, kept constant until larger icons are verified. */
export const ICON_SIDE = 16;

export type Rgba = readonly [number, number, number, number];
export const CLEAR: Rgba = [0, 0, 0, 0];

export interface Layer {
  readonly id: string;
  visible: boolean;
  opacity: number; // 0 to 1
  px: Uint8ClampedArray; // side × side × 4
}

export interface PixelDoc {
  readonly side: number;
  layers: Layer[];
  active: number; // index of the layer the tools draw on
}

export function blankDoc(side = ICON_SIDE): PixelDoc {
  return docFrom(new Uint8ClampedArray(side * side * 4), side);
}

/** A one-layer drawing of these pixels, which are copied and tidied. */
export function docFrom(px: Uint8ClampedArray, side = ICON_SIDE): PixelDoc {
  if (!Number.isInteger(side) || side < 1 || px.length !== side * side * 4)
    throw new Error("pixels are not the icon's size");
  return {
    side,
    layers: [{ id: "layer-1", visible: true, opacity: 1, px: tidy(new Uint8ClampedArray(px)) }],
    active: 0,
  };
}

export function activeLayer(doc: PixelDoc): Layer {
  const layer = doc.layers[doc.active];
  if (!layer) throw new Error("no active layer");
  return layer;
}

export function inside(doc: PixelDoc, x: number, y: number): boolean {
  return (
    Number.isInteger(x) && Number.isInteger(y) && x >= 0 && y >= 0 && x < doc.side && y < doc.side
  );
}

export function getPixel(px: Uint8ClampedArray, side: number, x: number, y: number): Rgba {
  const i = (y * side + x) * 4;
  return [px[i] ?? 0, px[i + 1] ?? 0, px[i + 2] ?? 0, px[i + 3] ?? 0];
}

/** Sets one pixel; a fully transparent colour is stored as (0,0,0,0). Returns whether it changed. */
export function setPixel(
  px: Uint8ClampedArray,
  side: number,
  x: number,
  y: number,
  c: Rgba,
): boolean {
  const i = (y * side + x) * 4;
  const v = c[3] === 0 ? CLEAR : c;
  if (px[i] === v[0] && px[i + 1] === v[1] && px[i + 2] === v[2] && px[i + 3] === v[3])
    return false;
  px.set(v, i);
  return true;
}

export function sameColour(a: Rgba, b: Rgba): boolean {
  return a[0] === b[0] && a[1] === b[1] && a[2] === b[2] && a[3] === b[3];
}

/** Clears the colour of every fully transparent pixel, in place. */
export function tidy(px: Uint8ClampedArray): Uint8ClampedArray {
  for (let i = 0; i < px.length; i += 4) {
    if (px[i + 3] === 0) px.fill(0, i, i + 3);
  }
  return px;
}

/**
 * The picture the icon will be: visible layers drawn bottom to top, each at its opacity
 * ("source over" on straight alpha), rounded to whole channel values.
 */
export function flatten(doc: PixelDoc): Uint8ClampedArray {
  const out = new Uint8ClampedArray(doc.side * doc.side * 4);
  for (const layer of doc.layers) {
    if (!layer.visible || layer.opacity <= 0) continue;
    for (let i = 0; i < out.length; i += 4) {
      const sa = ((layer.px[i + 3] ?? 0) / 255) * Math.min(layer.opacity, 1);
      if (sa === 0) continue;
      const da = (out[i + 3] ?? 0) / 255;
      const a = sa + da * (1 - sa);
      for (let c = 0; c < 3; c++) {
        out[i + c] = Math.round(
          ((layer.px[i + c] ?? 0) * sa + (out[i + c] ?? 0) * da * (1 - sa)) / a,
        );
      }
      out[i + 3] = Math.round(a * 255);
    }
  }
  return tidy(out);
}

/** "#rrggbb" or "#rrggbbaa" to a colour; undefined for anything else. */
export function parseHex(hex: string): Rgba | undefined {
  const m = /^#([0-9a-f]{2})([0-9a-f]{2})([0-9a-f]{2})([0-9a-f]{2})?$/i.exec(hex);
  if (!m) return undefined;
  const ch = (s: string | undefined, fallback: number) =>
    s === undefined ? fallback : parseInt(s, 16);
  return [ch(m[1], 0), ch(m[2], 0), ch(m[3], 0), ch(m[4], 255)];
}

/** A colour as "#rrggbb", with "aa" added when it is not opaque. */
export function toHex(c: Rgba): string {
  const parts = c[3] === 255 ? c.slice(0, 3) : c;
  return "#" + parts.map((v) => v.toString(16).padStart(2, "0")).join("");
}
