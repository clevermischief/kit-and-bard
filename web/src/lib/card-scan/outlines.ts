import { sleeveFaces } from "./sleeves";
import { edgeFaces, overlap } from "./edges";
import type { Crop, Point } from "./photo";

// Combine connected foreground against the table with independently verified straight edges.
export function findFaces(pixels: ImageData, smallCandidates?: Crop[]): Crop[] {
  const { width, height } = pixels;
  const mask = foregroundMask(pixels);
  const faces: Crop[] = [];
  for (let i = 0; i < mask.length; i++) {
    if (!mask[i]) continue;
    const box = component(mask, i, width, height);
    const w = box.right - box.left,
      h = box.bottom - box.top;
    const relativeArea = (w * h) / (width * height);
    const small = w < width * 0.075 || h < height * 0.08 || relativeArea < 0.018;
    if (
      small &&
      (!smallCandidates ||
        smallCandidates.length >= 64 ||
        Math.min(w, h) < 5 ||
        box.count < w * h * 0.72)
    )
      continue;
    if (relativeArea > 0.93 || !plausible(box, w, h)) continue;
    const candidate = {
      corners: box.corners.map((p) => ({ x: (100 * p.x) / width, y: (100 * p.y) / height })),
      left: (100 * box.left) / width,
      top: (100 * box.top) / height,
      right: (100 * box.right) / width,
      bottom: (100 * box.bottom) / height,
    };
    if (small) smallCandidates?.push(candidate);
    else faces.push(candidate);
  }
  const existing = reconcile(pixels, faces);
  const ink = sleeveFaces(pixels);
  return [
    ...existing,
    ...ink.filter((box) => !existing.some((r) => overlap(r, box).contained > 0.55)),
  ].slice(0, 32);
}
function foregroundMask({ width, height, data }: ImageData) {
  const corners = [0, width - 1, width * (height - 1), width * height - 1];
  const bg = [0, 1, 2].map((c) => {
    const samples = corners.map((i) => data[i * 4 + c] ?? 0).sort((a, b) => a - b);
    return ((samples[1] ?? 0) + (samples[2] ?? 0)) / 2;
  });
  const mask = new Uint8Array(width * height);
  for (let i = 0; i < mask.length; i++) {
    const delta = bg.reduce(
      (total, mean, channel) => total + Math.abs(mean - (data[i * 4 + channel] ?? 0)),
      0,
    );
    mask[i] = delta > 100 ? 1 : 0;
  }
  return mask;
}
function plausible(box: ReturnType<typeof component>, w: number, h: number) {
  const [tl, tr, br, bl] = box.corners;
  const distance = (a: Point, b: Point) => Math.hypot(a.x - b.x, a.y - b.y);
  const faceW = (distance(tl, tr) + distance(bl, br)) / 2,
    faceH = (distance(tl, bl) + distance(tr, br)) / 2;
  const ratio = Math.min(faceW, faceH) / Math.max(faceW, faceH);
  const boxRatio = Math.min(w, h) / Math.max(w, h);
  if (
    ((ratio < 0.44 || ratio > 0.86) && (boxRatio < 0.44 || boxRatio > 0.85)) ||
    box.count < w * h * 0.53
  )
    return false;
  return true;
}
function reconcile(pixels: ImageData, faces: Crop[]) {
  const { boundaries, divide } = edgeFaces(pixels);
  const area = (r: Crop) => (r.right - r.left) * (r.bottom - r.top);
  const separate: Crop[] = [];
  for (const face of faces) {
    const similarlySized = faces.some((other) => other !== face && area(other) > 0.65 * area(face));
    const cells = similarlySized ? [] : divide(face);
    if (cells.length) {
      separate.push(...cells);
      continue;
    }
    const children = boundaries.filter(
      (b) => overlap(face, b).contained > 0.9 && area(b) < 0.68 * area(face),
    );
    const groups = children.map((seed) =>
      children.filter((b) => {
        const w = (b.right - b.left) / (seed.right - seed.left),
          h = (b.bottom - b.top) / (seed.bottom - seed.top);
        return w > 0.68 && w < 1.47 && h > 0.68 && h < 1.47;
      }),
    );
    const coverage = (group: Crop[]) => group.reduce((sum, r) => sum + area(r), 0) / area(face);
    const group = groups
      .filter((group) => group.length >= 2)
      .sort((a, b) => coverage(b) - coverage(a))[0];
    if (group && coverage(group) > 0.62 && !similarlySized) separate.push(...group);
    else separate.push(face);
  }
  for (const box of boundaries) {
    if (faces.some((face) => overlap(face, box).contained > 0.45)) continue;
    if (!separate.some((f) => overlap(f, box).contained > 0.65)) separate.push(box);
  }
  return separate.sort((a, b) => a.top - b.top || a.left - b.left).slice(0, 32);
}
function component(mask: Uint8Array, start: number, width: number, height: number) {
  const queue = [start];
  const point = { x: start % width, y: Math.floor(start / width) };
  const corners: [Point, Point, Point, Point] = [point, point, point, point];
  mask[start] = 0;
  let left = width,
    right = 0,
    top = height,
    bottom = 0;
  function visit(i: number) {
    if (mask[i]) {
      mask[i] = 0;
      queue.push(i);
    }
  }
  for (let p = 0; p < queue.length; p++) {
    const i = queue[p];
    if (i === undefined) continue;
    const x = i % width,
      y = Math.floor(i / width);
    if (x + y < corners[0].x + corners[0].y) corners[0] = { x, y };
    if (x - y > corners[1].x - corners[1].y) corners[1] = { x, y };
    if (x + y > corners[2].x + corners[2].y) corners[2] = { x, y };
    if (x - y < corners[3].x - corners[3].y) corners[3] = { x, y };
    left = Math.min(left, x);
    right = Math.max(right, x + 1);
    top = Math.min(top, y);
    bottom = Math.max(bottom, y + 1);
    if (x > 0) visit(i - 1);
    if (x + 1 < width) visit(i + 1);
    if (y > 0) visit(i - width);
    if (y + 1 < height) visit(i + width);
  }
  return { left, right, top, bottom, corners, count: queue.length };
}
