import type { Picture } from "../pixel-resample";
import { distance, lab, nearest, type Lab } from "./colour";
import { validate } from "./mask";

export type Colour = readonly [number, number, number];
interface Sample {
  rgb: Colour;
  lab: Lab;
  weight: number;
}

/** Deterministic, bounded samples. Palette colours are representatives present in the source. */
function samples(pictures: readonly Picture[]): Sample[] {
  const out: Sample[] = [];
  if (pictures.length < 1 || pictures.length > 60) throw new Error("invalid picture count");
  const budget = Math.floor(4096 / pictures.length);
  for (const src of pictures) {
    validate(src);
    const step = Math.max(1, Math.ceil((src.width * src.height) / budget));
    for (let p = 0; p < src.width * src.height; p += step) {
      const i = p * 4,
        weight = (src.data[i + 3] ?? 0) / 255;
      if (!weight) continue;
      const rgb: Colour = [src.data[i] ?? 0, src.data[i + 1] ?? 0, src.data[i + 2] ?? 0];
      out.push({ rgb, lab: lab(...rgb), weight });
    }
  }
  return out;
}

function initial(points: readonly Sample[], count: number, lightness: number): Lab[] {
  const first = points[0];
  if (!first) return [];
  const centers: Lab[] = [first.lab];
  while (centers.length < count) {
    let score = 0,
      best: Sample | undefined;
    for (const p of points) {
      const d =
        distance(p.lab, centers[nearest(p.lab, centers, lightness)] ?? first.lab, lightness) *
        p.weight;
      if (d > score) {
        score = d;
        best = p;
      }
    }
    if (!best || score < 1e-10) break;
    centers.push(best.lab);
  }
  return centers;
}

function refine(points: readonly Sample[], centers: readonly Lab[], lightness: number): Lab[] {
  const sums = centers.map(() => [0, 0, 0, 0]);
  for (const p of points) {
    const sum = sums[nearest(p.lab, centers, lightness)];
    if (!sum) continue;
    for (let c = 0; c < 3; c++) sum[c] = (sum[c] ?? 0) + (p.lab[c] ?? 0) * p.weight;
    sum[3] = (sum[3] ?? 0) + p.weight;
  }
  return centers.map((center, i) => {
    const sum = sums[i],
      w = sum?.[3] ?? 0;
    return !sum || !w ? center : [(sum[0] ?? 0) / w, (sum[1] ?? 0) / w, (sum[2] ?? 0) / w];
  });
}

/** Learn once from one or several composited frames; reuse this palette across a sequence. */
export function learnPalette(pictures: readonly Picture[], count: number, lightness = 1): Colour[] {
  if (
    !Number.isInteger(count) ||
    count < 2 ||
    count > 16 ||
    !Number.isFinite(lightness) ||
    lightness < 0.1 ||
    lightness > 1
  )
    throw new Error("invalid palette settings");
  const points = samples(pictures);
  let centers = initial(points, count, lightness);
  for (let i = 0; i < 8; i++) centers = refine(points, centers, lightness);
  const colours = centers.map((center) => {
    let best = points[0],
      score = Infinity;
    for (const p of points) {
      const d = distance(p.lab, center, lightness);
      if (d < score) {
        best = p;
        score = d;
      }
    }
    return best?.rgb ?? ([0, 0, 0] as const);
  });
  return colours.filter((p, i) => colours.findIndex((c) => c.every((v, j) => v === p[j])) === i);
}

export function validatePalette(palette: readonly Colour[]): void {
  if (
    palette.length > 16 ||
    palette.some((c) => c.length !== 3 || c.some((v) => !Number.isInteger(v) || v < 0 || v > 255))
  ) {
    throw new Error("invalid palette");
  }
}

export function paletteLabels(src: Picture, palette: readonly Colour[]): Uint8Array {
  validate(src);
  validatePalette(palette);
  const centres = palette.map((c) => lab(...c)),
    cache = new Map<number, number>();
  const labels = new Uint8Array(src.width * src.height);
  if (!palette.length && src.data.some((v, i) => i % 4 === 3 && v > 0))
    throw new Error("empty palette");
  for (let p = 0; p < labels.length; p++) {
    const i = p * 4;
    if (!src.data[i + 3]) continue;
    const r = src.data[i] ?? 0,
      g = src.data[i + 1] ?? 0,
      b = src.data[i + 2] ?? 0;
    const key = r * 65536 + g * 256 + b;
    let label = cache.get(key);
    if (label === undefined) {
      label = nearest(lab(r, g, b), centres);
      cache.set(key, label);
    }
    labels[p] = label;
  }
  return labels;
}

export function quantize(src: Picture, palette: readonly Colour[]): Picture {
  const labels = paletteLabels(src, palette),
    data = src.data.slice();
  labels.forEach((label, p) => {
    const i = p * 4;
    if (!data[i + 3]) data.fill(0, i, i + 4);
    else data.set(palette[label] ?? [0, 0, 0], i);
  });
  return { width: src.width, height: src.height, data };
}
