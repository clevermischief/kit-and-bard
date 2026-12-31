import type { Crop, Point } from "./photo";
import { move, planeOf, sound, type PlaneMap } from "./quad";

// One matched point: (x, y) on the cover, (u, v) in the photo, and (cu, cv), where
// this match alone says the centre of the cover is in the photo.
export interface Pair {
  x: number;
  y: number;
  u: number;
  v: number;
  cu: number;
  cv: number;
  error: number;
}
interface Transform {
  a: number;
  b: number;
  c: number;
  d: number;
  e: number;
  f: number;
}
function predict(t: Transform, x: number, y: number): Point {
  return { x: t.a * x + t.b * y + t.e, y: t.c * x + t.d * y + t.f };
}
function similar(p: Pair, q: Pair): Transform | null {
  const x = p.x - q.x,
    y = p.y - q.y,
    u = p.u - q.u,
    v = p.v - q.v;
  const norm = x * x + y * y;
  if (norm < 144) return null;
  const a = (x * u + y * v) / norm,
    c = (x * v - y * u) / norm;
  if (a * a + c * c < 0.05 || a * a + c * c > 32) return null;
  return { a, b: -c, c, d: a, e: p.u - a * p.x + c * p.y, f: p.v - c * p.x - a * p.y };
}
const fits = (t: Transform, p: Pair, limit: number) =>
  (t.a * p.x + t.b * p.y + t.e - p.u) ** 2 + (t.c * p.x + t.d * p.y + t.f - p.v) ** 2 <= limit;
// The samples laid out for counting: coordinates side by side, four numbers
// each, and a number for the cover point each sample matched. Thousands of
// models are tried against them, so nothing is allocated per model.
function counting(samples: Pair[]) {
  const coordinates = new Float64Array(samples.length * 4),
    points = new Uint16Array(samples.length),
    known = new Map<number, number>();
  samples.forEach((p, i) => {
    coordinates.set([p.x, p.y, p.u, p.v], i * 4);
    const key = p.x + 4096 * p.y;
    if (!known.has(key)) known.set(key, known.size);
    points[i] = known.get(key) ?? 0;
  });
  const marks = new Uint32Array(samples.length);
  let serial = 0;
  // How many different cover points the model explains.
  return (t: Transform, limit: number) => {
    let count = 0;
    serial++;
    for (let i = 0; i < points.length; i++) {
      const x = coordinates[4 * i] ?? 0,
        y = coordinates[4 * i + 1] ?? 0,
        du = t.a * x + t.b * y + t.e - (coordinates[4 * i + 2] ?? 0),
        dv = t.c * x + t.d * y + t.f - (coordinates[4 * i + 3] ?? 0),
        point = points[i] ?? 0;
      if (du * du + dv * dv > limit || marks[point] === serial) continue;
      marks[point] = serial;
      count++;
    }
    return count;
  };
}
// The matches a model explains, counting each cover point once.
function support(explains: (p: Pair) => boolean, samples: Pair[]) {
  const hits: Pair[] = [],
    seen = new Set<number>();
  for (const p of samples) {
    if (!explains(p)) continue;
    const key = p.x + 4096 * p.y;
    if (!seen.has(key)) {
      seen.add(key);
      hits.push(p);
    }
  }
  return hits;
}
function affine(points: Pair[]) {
  const n = points.length,
    avg = (key: keyof Pair) => points.reduce((sum, p) => sum + p[key], 0) / n;
  const x = avg("x"),
    y = avg("y"),
    u = avg("u"),
    v = avg("v");
  let xx = 0,
    xy = 0,
    yy = 0,
    xu = 0,
    yu = 0,
    xv = 0,
    yv = 0;
  for (const p of points) {
    const dx = p.x - x,
      dy = p.y - y;
    xx += dx * dx;
    xy += dx * dy;
    yy += dy * dy;
    xu += dx * (p.u - u);
    yu += dy * (p.u - u);
    xv += dx * (p.v - v);
    yv += dy * (p.v - v);
  }
  const det = xx * yy - xy * xy;
  if (det < 1) return null;
  const a = (xu * yy - yu * xy) / det,
    b = (yu * xx - xu * xy) / det,
    c = (xv * yy - yv * xy) / det,
    d = (yv * xx - xv * xy) / det;
  if (a * d - b * c <= 0) return null;
  return { a, b, c, d, e: u - a * x - b * y, f: v - c * x - d * y };
}
const cornersOf = (front: { width: number; height: number }) => [
  { x: 0, y: 0 },
  { x: front.width, y: 0 },
  { x: front.width, y: front.height },
  { x: 0, y: front.height },
];
const reach = (points: Pair[], axis: "x" | "y") =>
  Math.max(...points.map((p) => p[axis])) - Math.min(...points.map((p) => p[axis]));
// A card seen at an angle is not a parallelogram. With enough matches spread
// over the cover, a plane map (quad.ts) is fitted to them, the matches it
// explains are collected again, and it is fitted once more. Its corners are
// offered only when it explains at least as many matches as the affine fit and
// stays a card-like outline close to it. Counts and limits are project choices.
function tilted(
  model: Transform,
  best: Pair[],
  samples: Pair[],
  front: { width: number; height: number },
) {
  const scale = Math.hypot(model.a, model.c),
    limit = Math.max(4, 0.035 * front.width * scale) ** 2;
  let hits = best,
    plane: PlaneMap | null = null;
  for (let round = 0; round < 2; round++) {
    if (
      hits.length < 16 ||
      reach(hits, "x") < 0.55 * front.width ||
      reach(hits, "y") < 0.55 * front.height
    )
      return null;
    const map = planeOf(hits);
    if (!map) return null;
    plane = map;
    hits = support((p) => {
      const at = move(map, p);
      return (at.x - p.u) ** 2 + (at.y - p.v) ** 2 <= limit;
    }, samples);
  }
  if (!plane || hits.length < best.length) return null;
  const map = plane,
    corners = cornersOf(front).map((corner) => move(map, corner)),
    allowed = 0.14 * front.width * scale;
  const near = corners.every((p, i) => {
    const flat = predict(model, cornersOf(front)[i]?.x ?? 0, cornersOf(front)[i]?.y ?? 0);
    return (
      Number.isFinite(p.x) &&
      Number.isFinite(p.y) &&
      Math.hypot(p.x - flat.x, p.y - flat.y) <= allowed
    );
  });
  return near && sound(corners) ? corners : null;
}

// Consensus fitting after Fischler & Bolles, Random Sample Consensus (1981),
// https://doi.org/10.1145/358669.358692. We enumerate top-ranked pairs and
// refine an affine fit. Support/spread thresholds are calibrated locally.
export function align(
  pairs: Pair[],
  front: { width: number; height: number },
  scene: { width: number; height: number },
) {
  const samples = pairs.sort((a, b) => a.error - b.error).slice(0, 110),
    explained = counting(samples);
  let best: Pair[] = [];
  for (let i = 0; i < Math.min(samples.length, 24); i++)
    for (let j = i + 1; j < Math.min(samples.length, 50); j++) {
      const p = samples[i],
        q = samples[j];
      if (!p || !q) continue;
      const model = similar(p, q);
      if (!model) continue;
      const limit = Math.max(4, 0.035 * front.width * Math.hypot(model.a, model.c)) ** 2;
      // Most models explain too few matches to beat the best so far: count before collecting.
      if (explained(model, limit) > best.length)
        best = support((sample) => fits(model, sample, limit), samples);
    }
  if (best.length < 7) return null;
  const spread = (axis: "x" | "y") =>
    Math.max(...best.map((p) => p[axis])) - Math.min(...best.map((p) => p[axis]));
  if (spread("x") < front.width * 0.24 || spread("y") < front.height * 0.22) return null;
  const model = affine(best);
  if (!model) return null;
  const percent = (p: Point) => ({ x: (100 * p.x) / scene.width, y: (100 * p.y) / scene.height }),
    corners = cornersOf(front).map((corner) => percent(predict(model, corner.x, corner.y))),
    slanted = tilted(model, best, samples, front)?.map(percent);
  const xs = corners.map((p) => p.x),
    ys = corners.map((p) => p.y);
  const crop: Crop = {
    left: Math.max(0, Math.min(...xs)),
    top: Math.max(0, Math.min(...ys)),
    right: Math.min(100, Math.max(...xs)),
    bottom: Math.min(100, Math.max(...ys)),
    corners,
  };
  // `tilted` is the outline of a card seen at an angle, when the matches support one.
  return { crop, inliers: best.length, ...(slanted ? { tilted: slanted } : {}) };
}
