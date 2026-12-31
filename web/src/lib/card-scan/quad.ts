import type { Point } from "./photo";

// A map from one flat picture to another: the nine numbers of a 3×3 matrix, row by
// row. This is a plane homography (Hartley & Zisserman, Multiple View Geometry in
// Computer Vision, 2nd ed., 2004, ch. 4). An affine map has 0, 0, 1 as its last row.
export type PlaneMap = readonly [
  number,
  number,
  number,
  number,
  number,
  number,
  number,
  number,
  number,
];
export const still: PlaneMap = [1, 0, 0, 0, 1, 0, 0, 0, 1];

// One point seen in both pictures: (x, y) in the first, (u, v) in the second.
export interface Match {
  x: number;
  y: number;
  u: number;
  v: number;
}

export function move(m: PlaneMap, p: Point): Point {
  const w = m[6] * p.x + m[7] * p.y + m[8];
  return { x: (m[0] * p.x + m[1] * p.y + m[2]) / w, y: (m[3] * p.x + m[4] * p.y + m[5]) / w };
}
// The map that applies `first` and then `second`.
export function compose(second: PlaneMap, first: PlaneMap): PlaneMap {
  const out: number[] = [];
  for (let row = 0; row < 3; row++)
    for (let col = 0; col < 3; col++) {
      let sum = 0;
      for (let k = 0; k < 3; k++) sum += (second[row * 3 + k] ?? 0) * (first[k * 3 + col] ?? 0);
      out.push(sum);
    }
  return plane(out);
}
function plane(values: readonly number[]): PlaneMap {
  const scale = values[8] && Math.abs(values[8]) > 1e-12 ? values[8] : 1,
    at = (i: number) => (values[i] ?? 0) / scale;
  return [at(0), at(1), at(2), at(3), at(4), at(5), at(6), at(7), at(8)];
}
// The same map when both pictures are measured in other units (sx, sy per old unit).
export function rescaled(m: PlaneMap, sx: number, sy: number): PlaneMap {
  return [
    m[0],
    (m[1] * sx) / sy,
    m[2] * sx,
    (m[3] * sy) / sx,
    m[4],
    m[5] * sy,
    m[6] / sx,
    m[7] / sy,
    m[8],
  ];
}

// Bring the row with the largest entry in `col` up to that position; null when the column is empty.
function pivoted(rows: number[][], col: number) {
  let pivot = col;
  for (let r = col + 1; r < rows.length; r++)
    if (Math.abs(rows[r]?.[col] ?? 0) > Math.abs(rows[pivot]?.[col] ?? 0)) pivot = r;
  const lead = rows[pivot];
  if (!lead || Math.abs(lead[col] ?? 0) < 1e-10) return null;
  rows[pivot] = rows[col] ?? lead;
  rows[col] = lead;
  return lead;
}
function clear(row: number[], lead: number[], col: number) {
  const factor = (row[col] ?? 0) / (lead[col] ?? 1);
  if (factor)
    for (let k = col; k < row.length; k++) row[k] = (row[k] ?? 0) - factor * (lead[k] ?? 0);
}
// Solve a small linear system by Gaussian elimination with partial pivoting.
function solve(rows: number[][], size: number) {
  for (let col = 0; col < size; col++) {
    const lead = pivoted(rows, col);
    if (!lead) return null;
    rows.forEach((row, r) => {
      if (r !== col) clear(row, lead, col);
    });
  }
  return rows.map((row, i) => (row[size] ?? 0) / (row[i] ?? 1));
}
// Least squares over the unknowns of `equations`, each a row of coefficients ending in its target.
function leastSquares(equations: number[][], size: number) {
  const normal = Array.from({ length: size }, () => new Array<number>(size + 1).fill(0));
  for (const eq of equations)
    for (let i = 0; i < size; i++) {
      const row = normal[i],
        left = eq[i] ?? 0;
      if (!row || !left) continue;
      for (let k = 0; k <= size; k++) row[k] = (row[k] ?? 0) + left * (eq[k] ?? 0);
    }
  return solve(normal, size);
}

// Move and scale points so they sit around the origin about one unit away, which
// keeps the fit well conditioned (Hartley, In Defense of the Eight-Point
// Algorithm, 1997, https://doi.org/10.1109/34.601246).
function centred(points: readonly Point[]) {
  let x = 0,
    y = 0,
    spread = 0;
  for (const p of points) {
    x += p.x;
    y += p.y;
  }
  x /= points.length;
  y /= points.length;
  for (const p of points) spread += Math.hypot(p.x - x, p.y - y);
  const scale = spread > 1e-9 ? (Math.SQRT2 * points.length) / spread : 1;
  const to: PlaneMap = [scale, 0, -scale * x, 0, scale, -scale * y, 0, 0, 1],
    back: PlaneMap = [1 / scale, 0, x, 0, 1 / scale, y, 0, 0, 1];
  return { to, back };
}
function fitted(points: readonly Match[], size: 6 | 8): PlaneMap | null {
  if (points.length < size / 2) return null;
  const from = centred(points.map((p) => ({ x: p.x, y: p.y }))),
    into = centred(points.map((p) => ({ x: p.u, y: p.v })));
  const equations: number[][] = [];
  for (const p of points) {
    const a = move(from.to, { x: p.x, y: p.y }),
      b = move(into.to, { x: p.u, y: p.v });
    if (size === 6) {
      equations.push([a.x, a.y, 1, 0, 0, 0, b.x], [0, 0, 0, a.x, a.y, 1, b.y]);
    } else {
      // Direct linear transform with the last entry fixed at 1.
      equations.push(
        [a.x, a.y, 1, 0, 0, 0, -b.x * a.x, -b.x * a.y, b.x],
        [0, 0, 0, a.x, a.y, 1, -b.y * a.x, -b.y * a.y, b.y],
      );
    }
  }
  const h = leastSquares(equations, size);
  if (!h) return null;
  const at = (i: number) => h[i] ?? 0;
  const inner: PlaneMap = [
    at(0),
    at(1),
    at(2),
    at(3),
    at(4),
    at(5),
    size === 8 ? at(6) : 0,
    size === 8 ? at(7) : 0,
    1,
  ];
  return compose(into.back, compose(inner, from.to));
}
// The affine map that best carries the matched points across, by least squares.
export const affineOf = (points: readonly Match[]) => fitted(points, 6);
// The plane map (homography) that best carries them across. It needs four or more
// points spread over the picture; the caller checks that the result is sane.
export const planeOf = (points: readonly Match[]) => fitted(points, 8);

// The plane map that carries the unit square onto four corners given in the
// order top left, top right, bottom right, bottom left (Heckbert, Fundamentals of
// Texture Mapping and Image Warping, 1989, §2.2). For a parallelogram it is affine.
export function ontoCorners(corners: readonly Point[]): PlaneMap | null {
  const [p0, p1, p2, p3] = corners;
  if (!p0 || !p1 || !p2 || !p3) return null;
  const sx = p0.x - p1.x + p2.x - p3.x,
    sy = p0.y - p1.y + p2.y - p3.y,
    dx1 = p1.x - p2.x,
    dx2 = p3.x - p2.x,
    dy1 = p1.y - p2.y,
    dy2 = p3.y - p2.y,
    det = dx1 * dy2 - dx2 * dy1;
  if (Math.abs(det) < 1e-12) return null;
  const g = (sx * dy2 - dx2 * sy) / det,
    h = (dx1 * sy - sx * dy1) / det;
  return [
    p1.x - p0.x + g * p1.x,
    p3.x - p0.x + h * p3.x,
    p0.x,
    p1.y - p0.y + g * p1.y,
    p3.y - p0.y + h * p3.y,
    p0.y,
    g,
    h,
    1,
  ];
}

// Whether four corners still form a card-like outline: convex, wound the same
// way, and with opposite sides of comparable length.
export function sound(corners: readonly Point[]) {
  if (corners.length !== 4) return false;
  const sides: number[] = [];
  let turn = 0;
  for (let i = 0; i < 4; i++) {
    const a = corners[i],
      b = corners[(i + 1) % 4],
      c = corners[(i + 2) % 4];
    if (!a || !b || !c) return false;
    const cross = (b.x - a.x) * (c.y - b.y) - (b.y - a.y) * (c.x - b.x);
    if (!cross || (turn && Math.sign(cross) !== turn)) return false;
    turn = Math.sign(cross);
    sides.push(Math.hypot(b.x - a.x, b.y - a.y));
  }
  const ratio = (p: number, q: number) => Math.min(p, q) / Math.max(p, q, 1e-9);
  return ratio(sides[0] ?? 0, sides[2] ?? 0) > 0.55 && ratio(sides[1] ?? 0, sides[3] ?? 0) > 0.55;
}
