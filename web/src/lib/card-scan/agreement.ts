import type { Point } from "./photo";
import { move, ontoCorners, type PlaneMap } from "./quad";

// Once a cover is placed in the photo, compare the two pictures part by part.
// Each tile is compared after removing its own brightness and contrast, so the
// result does not depend on the room's light or the camera's exposure.
const GW = 32,
  GH = 48,
  SIDE = 8,
  COLS = GW / SIDE;
export const TILES = (GW / SIDE) * (GH / SIDE);
const whole: Point[] = [
  { x: 0, y: 0 },
  { x: 100, y: 0 },
  { x: 100, y: 100 },
  { x: 0, y: 100 },
];
const steps = [1 / 6, 1 / 2, 5 / 6];

type Picture = { width: number; height: number; data: Uint8ClampedArray };
function greyAt(image: Picture, x: number, y: number) {
  if (x < 0 || y < 0 || x >= image.width || y >= image.height) return -1;
  const i = 4 * (y * image.width + x);
  return (
    0.299 * (image.data[i] ?? 0) +
    0.587 * (image.data[i + 1] ?? 0) +
    0.114 * (image.data[i + 2] ?? 0)
  );
}
// Average of nine samples inside one grid cell of the outline. `place` carries
// the unit square onto the outline: an affine map for a card seen flat, a
// perspective one for a card seen at an angle.
function cellGrey(image: Picture, place: PlaneMap, gx: number, gy: number) {
  let sum = 0,
    count = 0;
  for (const dx of steps)
    for (const dy of steps) {
      const at = move(place, { x: (gx + dx) / GW, y: (gy + dy) / GH }),
        grey = greyAt(
          image,
          Math.floor((at.x * image.width) / 100),
          Math.floor((at.y * image.height) / 100),
        );
      if (grey < 0) continue;
      sum += grey;
      count++;
    }
  return count ? Math.round(sum / count) : -1;
}

// Grey picture of a cover: the reference itself, or the area a placement covers
// in a photo (corners in percent of the photo). -1 marks samples outside it.
export function greyGrid(image: Picture, corners: Point[] = whole) {
  const place = ontoCorners(corners),
    grid = new Int16Array(GW * GH).fill(-1);
  if (!place) return grid;
  for (let gy = 0; gy < GH; gy++)
    for (let gx = 0; gx < GW; gx++) grid[gy * GW + gx] = cellGrey(image, place, gx, gy);
  return grid;
}

// Normalised correlation of each tile. NaN where the reference tile is too plain
// to say anything, or the photo does not cover it.
export function tileScores(seen: Int16Array, reference: Int16Array) {
  const scores = new Float32Array(TILES).fill(NaN);
  for (let tile = 0; tile < TILES; tile++) {
    const left = (tile % COLS) * SIDE,
      top = Math.floor(tile / COLS) * SIDE;
    let n = 0,
      a = 0,
      b = 0,
      aa = 0,
      bb = 0,
      ab = 0;
    for (let y = 0; y < SIDE; y++)
      for (let x = 0; x < SIDE; x++) {
        const i = (top + y) * GW + left + x,
          p = seen[i] ?? -1,
          q = reference[i] ?? -1;
        if (p < 0 || q < 0) continue;
        n++;
        a += p;
        b += q;
        aa += p * p;
        bb += q * q;
        ab += p * q;
      }
    if (n < 40) continue;
    const va = aa - (a * a) / n,
      vb = bb - (b * b) / n;
    if (vb / n < 30) continue;
    scores[tile] = va / n < 4 ? 0 : (ab - (a * b) / n) / Math.sqrt(va * vb);
  }
  return scores;
}

// Covers in a series share a logo and layout. For each cover, mark how much each
// tile differs from the covers it resembles: 0 for shared layout, 1 for a part
// only this cover has. A card is then judged on the parts that tell it apart
// from its look-alikes, the idea behind one-vs-one features in fine-grained
// recognition (Berg & Belhumeur, POOF, 2013, https://doi.org/10.1109/CVPR.2013.128).
// Here the parts are a fixed grid and the measure is plain correlation; the
// thresholds are calibrated on household photos.
export function lookalikeWeights(grids: readonly Int16Array[]) {
  const alike: number[][] = grids.map(() => []);
  for (let i = 0; i < grids.length; i++)
    for (let j = i + 1; j < grids.length; j++) {
      const a = grids[i],
        b = grids[j];
      if (!a || !b) continue;
      let shared = 0;
      for (const score of tileScores(a, b)) if (score >= 0.6) shared++;
      if (shared < 4) continue;
      alike[i]?.push(j);
      alike[j]?.push(i);
    }
  return grids.map((own, i) => {
    const weights = new Float32Array(TILES).fill(1);
    for (const j of alike[i] ?? []) {
      const other = grids[j];
      if (!other) continue;
      tileScores(other, own).forEach((score, tile) => {
        if (!Number.isNaN(score))
          weights[tile] = Math.min(weights[tile] ?? 1, 1 - Math.max(0, score));
      });
    }
    return weights;
  });
}

// `whole`: share of the cover's textured tiles that agree. `distinct`: the same
// share counted only over the parts that differ from look-alike covers.
export function agreementOf(scores: Float32Array, weights: Float32Array | undefined) {
  let tiles = 0,
    agree = 0,
    mass = 0,
    kept = 0;
  scores.forEach((score, tile) => {
    if (Number.isNaN(score)) return;
    const weight = weights?.[tile] ?? 1;
    tiles++;
    mass += weight;
    if (score < 0.5) return;
    agree++;
    kept += weight;
  });
  const whole = tiles >= 8 ? agree / tiles : 0;
  return { whole, distinct: tiles >= 8 && mass > 1.5 ? kept / mass : whole };
}
