import { placement, shrink, type Picture } from "../pixel-resample";
import { cropBounds, subjectBounds, type Bounds } from "./fit";
import { applyMask, validate } from "./mask";
import { learnPalette, paletteLabels, quantize, type Colour } from "./palette";
import { channel } from "./colour";

export interface Settings {
  colours: number;
  padding: number;
  fit: boolean;
  smooth: boolean;
}
export interface Variant {
  method: "original" | "cutout" | "after" | "vote" | "smooth";
  pixels: Uint8ClampedArray;
  palette: Colour[];
}
export interface Conversion {
  variants: Variant[];
  bounds: Bounds | undefined;
}

/** Mild 3×3 bilateral smoothing. It cannot infer material colour or remove strong shadows. */
export function smoothPicture(src: Picture): Picture {
  validate(src);
  const data = src.data.slice();
  for (let y = 0; y < src.height; y++) {
    for (let x = 0; x < src.width; x++) smoothCell(src, data, x, y);
  }
  return { width: src.width, height: src.height, data };
}

function smoothCell(src: Picture, out: Uint8ClampedArray, x: number, y: number): void {
  const at = (y * src.width + x) * 4;
  if (!src.data[at + 3]) {
    out.fill(0, at, at + 4);
    return;
  }
  const sum = [0, 0, 0];
  let weight = 0;
  for (let dy = -1; dy <= 1; dy++) {
    for (let dx = -1; dx <= 1; dx++) {
      const nx = x + dx,
        ny = y + dy;
      if (nx < 0 || ny < 0 || nx >= src.width || ny >= src.height) continue;
      const i = (ny * src.width + nx) * 4;
      let delta = 0;
      for (let c = 0; c < 3; c++)
        delta += (channel(src.data, i + c) - channel(src.data, at + c)) ** 2;
      const w =
        (Math.exp(-delta / (2 * 24 ** 2) - (dx * dx + dy * dy) / 2) * channel(src.data, i + 3)) /
        255;
      weight += w;
      for (let c = 0; c < 3; c++) sum[c] = channel(sum, c) + channel(src.data, i + c) * w;
    }
  }
  for (let c = 0; c < 3; c++) out[at + c] = weight ? Math.round(channel(sum, c) / weight) : 0;
}

function voteCell(src: Picture, labels: Uint8Array, cell: Bounds, count: number): number {
  const votes = new Float64Array(count);
  for (let y = Math.floor(cell.y); y < Math.ceil(cell.y + cell.height); y++) {
    for (let x = Math.floor(cell.x); x < Math.ceil(cell.x + cell.width); x++) {
      const p = y * src.width + x,
        label = labels[p] ?? 0;
      const area =
        (Math.min(x + 1, cell.x + cell.width) - Math.max(x, cell.x)) *
        (Math.min(y + 1, cell.y + cell.height) - Math.max(y, cell.y));
      votes[label] = (votes[label] ?? 0) + area * (src.data[p * 4 + 3] ?? 0);
    }
  }
  let best = 0;
  for (let i = 1; i < votes.length; i++) if ((votes[i] ?? 0) > (votes[best] ?? 0)) best = i;
  return best;
}

/** Alpha comes from the established area average; colour is a weighted winning label. */
export function dominant(src: Picture, palette: readonly Colour[], side = 16): Uint8ClampedArray {
  if (!Number.isInteger(side) || side < 1 || side > 16) throw new Error("invalid output size");
  const labels = paletteLabels(src, palette),
    out = shrink(src, "contain", undefined, side);
  const a = placement(src, "contain", undefined, side);
  for (let y = 0; y < a.dh; y++) {
    for (let x = 0; x < a.dw; x++) {
      const i = ((a.oy + y) * side + a.ox + x) * 4;
      if (!out[i + 3]) continue;
      const cell = {
        x: (x * src.width) / a.dw,
        y: (y * src.height) / a.dh,
        width: src.width / a.dw,
        height: src.height / a.dh,
      };
      out.set(palette[voteCell(src, labels, cell, palette.length)] ?? [0, 0, 0], i);
    }
  }
  return out;
}

function padded(pixels: Uint8ClampedArray, padding: number): Uint8ClampedArray {
  const side = 16 - padding * 2,
    out = new Uint8ClampedArray(1024);
  for (let y = 0; y < side; y++)
    out.set(pixels.subarray(y * side * 4, (y + 1) * side * 4), ((y + padding) * 16 + padding) * 4);
  return out;
}

export function compare(src: Picture, mask: Uint8Array, settings: Settings): Conversion {
  const masked = applyMask(src, mask),
    bounds = subjectBounds(masked);
  if (!Number.isInteger(settings.padding) || settings.padding < 0 || settings.padding > 6)
    throw new Error("invalid padding");
  const cropped = settings.fit && bounds ? cropBounds(masked, bounds) : masked;
  const padding = settings.fit ? settings.padding : 0,
    side = 16 - padding * 2;
  const average = shrink(cropped, "contain", undefined, side);
  const small: Picture = { width: side, height: side, data: average };
  const afterPalette = learnPalette([small], settings.colours),
    palette = learnPalette([cropped], settings.colours);
  const variants: Variant[] = [
    { method: "original", pixels: shrink(src, "contain"), palette: [] },
    { method: "cutout", pixels: padded(average, padding), palette: [] },
    {
      method: "after",
      pixels: padded(quantize(small, afterPalette).data, padding),
      palette: afterPalette,
    },
    { method: "vote", pixels: padded(dominant(cropped, palette, side), padding), palette },
  ];
  if (settings.smooth) {
    const smooth = smoothPicture(cropped),
      colours = learnPalette([smooth], settings.colours, 0.35);
    variants.push({
      method: "smooth",
      pixels: padded(dominant(smooth, colours, side), padding),
      palette: colours,
    });
  }
  return { variants, bounds };
}
