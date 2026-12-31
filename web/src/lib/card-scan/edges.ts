import type { Crop } from "./photo";

interface Run {
  at: number;
  start: number;
  end: number;
}
interface EdgeMap {
  runs: Run[];
  mask: Uint8Array;
  stride: number;
}

function difference(data: Uint8ClampedArray, i: number, step: number) {
  let sum = 0;
  for (let c = 0; c < 3; c++)
    sum += Math.abs((data[i + step + c] ?? 0) - (data[i - step + c] ?? 0));
  return sum;
}
function edges(image: ImageData, vertical: boolean): EdgeMap {
  const { width, height, data } = image;
  const across = vertical ? width : height,
    stride = vertical ? height : width;
  const mask = new Uint8Array(across * stride);
  const runs: Run[] = [];
  const minLength = Math.max(8, Math.round(Math.min(width, height) * 0.09));
  for (let at = 1; at < across - 1; at++) {
    let start = 0,
      last = -5;
    for (let along = 0; along <= stride; along++) {
      const i = 4 * (vertical ? along * width + at : at * width + along);
      const step = vertical ? 4 : width * 4;
      const delta = along < stride ? difference(data, i, step) : 0;
      if (delta >= 95) {
        mask[at * stride + along] = 1;
        if (along - last > 3) start = along;
        last = along;
      }
      if ((along - last === 3 || along === stride) && last - start >= minLength)
        runs.push({ at, start, end: last });
    }
  }
  return { runs: strongest(runs), mask, stride };
}
function strongest(runs: Run[]) {
  const selected: Run[] = [];
  for (const run of runs.sort((a, b) => b.end - b.start - (a.end - a.start))) {
    if (
      !selected.some(
        (r) =>
          Math.abs(r.at - run.at) <= 2 &&
          Math.abs(r.start - run.start) <= 4 &&
          Math.abs(r.end - run.end) <= 4,
      )
    )
      selected.push(run);
    if (selected.length >= 100) break;
  }
  return selected;
}

function spans(edge: EdgeMap, dimension: number) {
  const axes: number[] = [];
  for (const run of edge.runs) {
    if (!axes.some((value) => Math.abs(value - run.at) <= 2)) axes.push(run.at);
    if (axes.length >= 30) break;
  }
  axes.sort((a, b) => a - b);
  const result = [];
  for (const left of axes)
    for (const right of axes)
      if (right - left >= dimension * 0.085) result.push([left, right] as const);
  return result;
}

function lineEvidence(edge: EdgeMap) {
  const { mask, stride } = edge,
    prefix = new Uint16Array(mask.length);
  for (let base = 0; base < mask.length; base += stride) {
    let sum = 0;
    for (let i = 0; i < stride; i++) prefix[base + i] = sum += mask[base + i] ?? 0;
  }
  function density(at: number, from: number, to: number) {
    const base = at * stride;
    if (base < 0 || base >= mask.length) return 0;
    return (
      ((prefix[base + to] ?? 0) - (from ? (prefix[base + from - 1] ?? 0) : 0)) / (to - from + 1)
    );
  }
  return (at: number, from: number, to: number) => {
    const line = Math.max(
      density(at, from, to),
      density(at + 1, from, to),
      density(at - 1, from, to),
    );
    const flank = Math.min(density(at + 4, from, to), density(at - 4, from, to));
    return line - 0.25 * flank;
  };
}

export function overlap(a: Crop, b: Crop) {
  const shared =
    Math.max(0, Math.min(a.right, b.right) - Math.max(a.left, b.left)) *
    Math.max(0, Math.min(a.bottom, b.bottom) - Math.max(a.top, b.top));
  const area = (r: Crop) => (r.right - r.left) * (r.bottom - r.top);
  return {
    iou: shared / (area(a) + area(b) - shared),
    contained: shared / Math.min(area(a), area(b)),
  };
}

// Verify the four sides of rectangles suggested by long horizontal and vertical edge runs.
function seam(lo: number, hi: number, score: (at: number) => number) {
  let best = 0,
    pos = 0;
  for (let at = Math.ceil(lo + 0.36 * (hi - lo)); at <= lo + 0.64 * (hi - lo); at++) {
    const value = score(at) - 0.16 * Math.abs((at - lo) / (hi - lo) - 0.5);
    if (value > best) {
      best = value;
      pos = at;
    }
  }
  return best > 0.55 ? pos : 0;
}
function divisions(start: number, end: number, middle: number) {
  return middle ? [start, middle, end + 1] : [start, end + 1];
}
function borderScore(sides: number[]) {
  const sum = sides.reduce((a, b) => a + b, 0);
  return (sides[0] ?? 0) < 0.18 || (sides[1] ?? 0) < 0.44 || (sides[3] ?? 0) < 0.78 || sum < 2.85
    ? 0
    : sum;
}
export function edgeFaces(image: ImageData) {
  const xs = edges(image, true),
    ys = edges(image, false);
  const scored: { box: Crop; score: number }[] = [];
  const vertical = lineEvidence(xs),
    horizontal = lineEvidence(ys);
  const horizontalSpans = spans(ys, image.height);
  for (const [left, right] of spans(xs, image.width)) {
    for (const [top, bottom] of horizontalSpans) {
      const w = right - left,
        h = bottom - top,
        ratio = Math.min(w, h) / Math.max(w, h);
      if (ratio < 0.53 || ratio > 0.8 || w * h < image.width * image.height * 0.022) continue;
      const sides = [
        vertical(left, top, bottom),
        vertical(right, top, bottom),
        horizontal(top, left, right),
        horizontal(bottom, left, right),
      ].sort((a, b) => a - b);
      const sum = borderScore(sides);
      if (!sum) continue;
      scored.push({
        box: {
          left: (100 * left) / image.width,
          right: (100 * (right + 1)) / image.width,
          top: (100 * top) / image.height,
          bottom: (100 * (bottom + 1)) / image.height,
        },
        score:
          sum -
          2.4 * Math.abs(0.65 - ratio) +
          0.25 * Math.sqrt((w * h) / (image.width * image.height)),
      });
    }
  }
  const result: Crop[] = [];
  for (const { box } of scored.sort((a, b) => b.score - a.score)) {
    if (!result.some((r) => overlap(r, box).contained > 0.75)) result.push(box);
    if (result.length === 32) break;
  }
  function divide(box: Crop): Crop[] {
    const x0 = Math.round((box.left * image.width) / 100),
      x1 = Math.round((box.right * image.width) / 100) - 1;
    const y0 = Math.round((box.top * image.height) / 100),
      y1 = Math.round((box.bottom * image.height) / 100) - 1;
    const x = seam(x0, x1, (at) => vertical(at, y0, y1)),
      y = seam(y0, y1, (at) => horizontal(at, x0, x1));
    const xx = divisions(x0, x1, x),
      yy = divisions(y0, y1, y);
    if (!x && !y) return [];
    const w = Math.max((xx[1] ?? 0) - x0, x ? x1 + 1 - x : 0),
      h = Math.max((yy[1] ?? 0) - y0, y ? y1 + 1 - y : 0);
    const ratio = Math.min(w, h) / Math.max(w, h);
    if (ratio < 0.53 || ratio > 0.81) return [];
    const cells: Crop[] = [];
    for (const left of xx.slice(0, -1))
      for (const top of yy.slice(0, -1)) {
        cells.push({
          left: (100 * left) / image.width,
          right: (100 * Math.min(left + w, x1 + 1)) / image.width,
          top: (100 * top) / image.height,
          bottom: (100 * Math.min(top + h, y1 + 1)) / image.height,
        });
      }
    // Internal artwork often has straight lines, too. Require independent
    // perimeter proposals in multiple cells before splitting a connected front.
    if (
      x &&
      y &&
      Math.min(vertical(x, y0, y), vertical(x, y, y1), horizontal(y, x0, x), horizontal(y, x, x1)) >
        0.35
    )
      return cells;
    return cells.filter((cell) => result.some((r) => overlap(r, cell).iou > 0.48)).length >= 2
      ? cells
      : [];
  }
  return { boundaries: result, divide };
}
