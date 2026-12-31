// A compact signature for an upright, guided crop. Low scores indicate similar covers.
// Keep a per-channel mean to distinguish different flat-coloured layouts.
export const GRID = 24;

export function signature(pixels: Uint8ClampedArray): Float32Array {
  if (pixels.length !== GRID * GRID * 4) throw new Error("invalid_scan_grid");
  const means = [0, 0, 0];
  for (let i = 0; i < pixels.length; i++) {
    if (i % 4 !== 3) means[i % 4] = (means[i % 4] ?? 0) + (pixels[i] ?? 0) / (GRID * GRID);
  }
  const values = new Float32Array(GRID * GRID * 3 + 3);
  for (let i = 0; i < GRID * GRID; i++) {
    for (let channel = 0; channel < 3; channel++)
      values[i * 3 + channel] = (pixels[i * 4 + channel] ?? 0) - (means[channel] ?? 0);
  }
  const norm = Math.max(
    15,
    Math.sqrt(values.reduce((sum, v) => sum + v * v, 0) / (GRID * GRID * 3)),
  );
  for (let i = 0; i < values.length - 3; i++) values[i] = (values[i] ?? 0) / norm;
  means.forEach((mean, i) => {
    values[values.length - 3 + i] = mean / 255;
  });
  return values;
}

export function distance(a: Float32Array, b: Float32Array): number {
  const end = a.length - 3;
  let difference = 0;
  for (let i = 0; i < end; i++) difference += Math.min(2, Math.abs((a[i] ?? 0) - (b[i] ?? 0)));
  let colour = 0;
  for (let i = end; i < a.length; i++) colour += Math.abs((a[i] ?? 0) - (b[i] ?? 0));
  return difference / end + colour / 15;
}

export interface CoverReference {
  id: string;
  features: Float32Array;
}
const greyCache = new WeakMap<Float32Array, Float32Array>();
function grey(values: Float32Array) {
  const cached = greyCache.get(values);
  if (cached) return cached;
  const samples = new Float32Array(GRID * GRID);
  for (let i = 0; i < samples.length; i++)
    samples[i] =
      0.299 * (values[i * 3] ?? 0) +
      0.587 * (values[i * 3 + 1] ?? 0) +
      0.114 * (values[i * 3 + 2] ?? 0);
  greyCache.set(values, samples);
  return samples;
}

// Divide the face into local patches. Normalize light independently in each
// patch and discard the worst third, which can be hidden by a sleeve reflection.
const rotations = [-5, 0, 5].map((degrees) => {
  const angle = (degrees * Math.PI) / 180,
    cos = Math.cos(angle),
    sin = Math.sin(angle);
  return Array.from({ length: 16 }, (_, tile) => {
    const pairs = [];
    for (let y = 0; y < 5; y++)
      for (let x = 0; x < 5; x++) {
        const u = 2 + (tile % 4) * 5 + x,
          v = 2 + Math.floor(tile / 4) * 5 + y;
        const dx = u - (GRID - 1) / 2,
          dy = v - (GRID - 1) / 2;
        const rx = Math.round((GRID - 1) / 2 + dx * cos - dy * sin * 1.5),
          ry = Math.round((GRID - 1) / 2 + (dx * sin) / 1.5 + dy * cos);
        pairs.push([v * GRID + u, ry * GRID + rx] as const);
      }
    return pairs;
  });
});
function structuralDistance(probe: Float32Array, ref: Float32Array) {
  let best = 1;
  for (const tiles of rotations) {
    const costs = [];
    for (const pairs of tiles) {
      let a = 0,
        b = 0,
        aa = 0,
        bb = 0,
        ab = 0;
      for (const [i, j] of pairs) {
        const x = probe[i] ?? 0,
          y = ref[j] ?? 0;
        a += x;
        b += y;
        aa += x * x;
        bb += y * y;
        ab += x * y;
      }
      const va = aa - (a * a) / 25,
        vb = bb - (b * b) / 25;
      if (va > 0.18 && vb > 0.18) costs.push(1 - (ab - (a * b) / 25) / Math.sqrt(va * vb));
    }
    if (costs.length < 9) continue;
    costs.sort((a, b) => a - b);
    const keep = Math.max(8, Math.ceil(costs.length * 0.68));
    best = Math.min(best, 0.07 + costs.slice(0, keep).reduce((a, b) => a + b, 0) / keep);
  }
  return best;
}
export function rankCovers(probe: Float32Array, refs: readonly CoverReference[]) {
  const local = grey(probe);
  return refs
    .map((ref) => ({
      id: ref.id,
      score: Math.min(distance(probe, ref.features), structuralDistance(local, grey(ref.features))),
    }))
    .sort((a, b) => a.score - b.score);
}
export function artCandidate(ranked: ReturnType<typeof rankCovers>): string | null {
  const [best, next] = ranked;
  if (!best || best.score > 0.35 || (next && next.score - best.score < 0.12)) return null;
  return best.id;
}

export { textCandidate, coverWords } from "./lettering";
