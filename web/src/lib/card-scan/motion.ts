import { compose, rescaled, still, type Match, type PlaneMap } from "./quad";
import { wasmFast9, wasmOpticalFlow } from "./wasm";

// How the camera picture moved from one frame to the next. A few dozen corners
// are followed with pyramidal Lucas-Kanade optical flow (Lucas & Kanade, 1981;
// Bouguet, Pyramidal Implementation of the Lucas Kanade Feature Tracker, 2000),
// in JSFeat's implementation, on a small grey copy of the frame. One map for the
// whole picture is then fitted by consensus (Fischler & Bolles, 1981,
// https://doi.org/10.1145/358669.358692): the cards lie on one page or table, so
// one map moves every outline. The map is a move, turn and resize only. On the
// mobile camera an affine map was fitted to a turning page and sheared the
// outlines; a hand-held camera does not shear the picture between two frames.
// Corners come from JSFeat's FAST detector (Rosten & Drummond, 2006,
// https://doi.org/10.1007/11744023_34), one per grid cell so they cover the
// frame. Sizes, counts and tolerances are project choices measured on phone
// recordings.
const WINDOW = 15,
  MOST = 140,
  FEW = 90,
  CELL = 16,
  // Pixels of the small frame a followed corner may sit from the common map.
  TOLERANCE = 1.2,
  TRIES = 48;

export interface Moved {
  // Where each point of the previous frame is in this one, in percent of the
  // frame. Null when the picture could not be followed across this step.
  shift: PlaneMap | null;
  followed: number;
  agreed: number;
  // Every corner that was looked for, three numbers each: where it was in the
  // previous frame (x, y in percent of the frame) and 1 when it moved with the
  // picture, 0 when it moved otherwise or was lost. A card whose corners mostly
  // did not move with the picture is being covered, turned or taken away.
  corners: Float32Array;
}

function toGray(rgba: Uint8ClampedArray, out: Uint8Array) {
  for (let i = 0; i < out.length; i++) {
    const p = i * 4;
    out[i] = (77 * (rgba[p] ?? 0) + 150 * (rgba[p + 1] ?? 0) + 29 * (rgba[p + 2] ?? 0) + 128) >> 8;
  }
}

function similarity(p: Match, q: Match): PlaneMap | null {
  const x = p.x - q.x,
    y = p.y - q.y,
    norm = x * x + y * y;
  if (norm < 400) return null;
  const a = (x * (p.u - q.u) + y * (p.v - q.v)) / norm,
    c = (x * (p.v - q.v) - y * (p.u - q.u)) / norm;
  return [a, -c, p.u - a * p.x + c * p.y, c, a, p.v - c * p.x - a * p.y, 0, 0, 1];
}
// The move, turn and resize that best carries the matched points across, by least squares.
function similarityOf(points: readonly Match[]): PlaneMap | null {
  const n = points.length;
  let x = 0,
    y = 0,
    u = 0,
    v = 0;
  for (const p of points) {
    x += p.x / n;
    y += p.y / n;
    u += p.u / n;
    v += p.v / n;
  }
  let along = 0,
    across = 0,
    spread = 0;
  for (const p of points) {
    const dx = p.x - x,
      dy = p.y - y;
    along += dx * (p.u - u) + dy * (p.v - v);
    across += dx * (p.v - v) - dy * (p.u - u);
    spread += dx * dx + dy * dy;
  }
  if (spread < 1) return null;
  const a = along / spread,
    c = across / spread;
  return [a, -c, u - a * x + c * y, c, a, v - c * x - a * y, 0, 0, 1];
}
function agreeing(map: PlaneMap, pairs: readonly Match[], tolerance: number) {
  const limit = tolerance * tolerance;
  return pairs.filter((p) => {
    const dx = map[0] * p.x + map[1] * p.y + map[2] - p.u,
      dy = map[3] * p.x + map[4] * p.y + map[5] - p.v;
    return dx * dx + dy * dy <= limit;
  });
}
const span = (points: readonly Match[], axis: "x" | "y") =>
  Math.max(...points.map((p) => p[axis])) - Math.min(...points.map((p) => p[axis]));
// Whether a map is one a hand-held camera makes between two frames and most of
// the followed corners agree on. Otherwise the estimate is noise, or most of the
// picture moved some other way, and the step counts as lost. The agreeing corners
// need only a little spread: a single card on a plain table is all there is to follow.
function sound(
  map: PlaneMap,
  hits: readonly Match[],
  pairs: number,
  frame: { width: number; height: number },
) {
  const scale = Math.hypot(map[0], map[3]),
    turn = Math.abs(Math.atan2(map[3], map[0]));
  if (scale < 0.8 || scale > 1.25 || turn > 0.35) return false;
  if (Math.abs(map[2]) > 0.35 * frame.width || Math.abs(map[5]) > 0.35 * frame.height) return false;
  if (hits.length < Math.max(12, 0.5 * pairs)) return false;
  return span(hits, "x") >= 0.15 * frame.width && span(hits, "y") >= 0.15 * frame.height;
}
// The map most followed corners agree on, refitted over those corners.
function consensus(pairs: readonly Match[], next: () => number) {
  let best: Match[] = [];
  for (let i = 0; i < TRIES && best.length < 0.9 * pairs.length; i++) {
    const p = pairs[Math.floor(next() * pairs.length)],
      q = pairs[Math.floor(next() * pairs.length)],
      model = p && q && p !== q ? similarity(p, q) : null;
    if (!model) continue;
    const hits = agreeing(model, pairs, TOLERANCE);
    if (hits.length > best.length) best = hits;
  }
  if (best.length < 10) return null;
  const first = similarityOf(best),
    wider = first ? agreeing(first, pairs, TOLERANCE) : [],
    map = wider.length >= best.length ? similarityOf(wider) : first;
  return map ? { map, hits: wider.length >= best.length ? wider : best } : null;
}

// The corners the flow found again inside the frame, as matched points.
function matched(
  flow: { held: Float32Array; moved: Float32Array; status: Uint8Array; count: number },
  frame: { width: number; height: number },
) {
  const pairs: Match[] = [];
  for (let i = 0; i < flow.count; i++) {
    const u = flow.moved[2 * i] ?? -1,
      v = flow.moved[2 * i + 1] ?? -1;
    if (flow.status[i] && u >= 0 && v >= 0 && u < frame.width && v < frame.height)
      pairs.push({ x: flow.held[2 * i] ?? 0, y: flow.held[2 * i + 1] ?? 0, u, v });
  }
  return pairs;
}
// Every corner looked for, with whether it moved with the picture.
function reported(
  held: Float32Array,
  count: number,
  hits: readonly Match[],
  frame: { width: number; height: number },
) {
  const out = new Float32Array(3 * count),
    agreed = new Set(hits.map((hit) => hit.x + 4096 * hit.y));
  for (let i = 0; i < count; i++) {
    const x = held[2 * i] ?? 0,
      y = held[2 * i + 1] ?? 0;
    out.set(
      [(100 * x) / frame.width, (100 * y) / frame.height, agreed.has(x + 4096 * y) ? 1 : 0],
      3 * i,
    );
  }
  return out;
}

function fillCorners(
  gray: Uint8Array,
  frame: { width: number; height: number; cols: number },
  taken: Uint8Array,
  held: Float32Array,
  count: number,
): number {
  const cellOf = (x: number, y: number) => Math.floor(y / CELL) * frame.cols + Math.floor(x / CELL);
  taken.fill(0);
  for (let i = 0; i < count; i++) taken[cellOf(held[2 * i] ?? 0, held[2 * i + 1] ?? 0)] = 1;
  const raw = wasmFast9(gray, frame.width, frame.height, WINDOW, 20),
    best = new Map<number, { x: number; y: number; score: number }>();
  for (let i = 0; i < raw.length; i += 3) {
    const x = raw[i] ?? 0,
      y = raw[i + 1] ?? 0,
      score = raw[i + 2] ?? 0;
    const cell = cellOf(x, y);
    if (!taken[cell] && score > (best.get(cell)?.score ?? 0)) best.set(cell, { x, y, score });
  }
  let nextCount = count;
  for (const corner of [...best.values()].sort((a, b) => b.score - a.score)) {
    if (nextCount >= MOST) break;
    held[2 * nextCount] = corner.x;
    held[2 * nextCount + 1] = corner.y;
    nextCount++;
  }
  return nextCount;
}

// Follows the picture across successive small frames of one size.
export function motion(width: number, height: number) {
  let before = new Uint8Array(width * height),
    now = new Uint8Array(width * height);
  let held = new Float32Array(2 * MOST),
    moved = new Float32Array(2 * MOST),
    count = 0,
    started = false,
    seed = 12345;
  const status = new Uint8Array(MOST),
    cols = Math.ceil(width / CELL),
    taken = new Uint8Array(cols * Math.ceil(height / CELL));
  // A fixed sequence, so the same frames always give the same answer.
  const next = () => (seed = (seed * 1664525 + 1013904223) >>> 0) / 4294967296;

  function track(): Moved {
    wasmOpticalFlow(
      { prev: before, curr: now, width, height, prevXY: held, count, winSize: WINDOW, maxIter: 20 },
      moved,
      status,
    );
    const pairs = matched({ held, moved, status, count }, { width, height }),
      fit = pairs.length >= 10 ? consensus(pairs, next) : null,
      good =
        !!fit &&
        pairs.length >= 0.5 * count &&
        sound(fit.map, fit.hits, pairs.length, { width, height }),
      corners = reported(held, count, good && fit ? fit.hits : [], { width, height });
    count = 0;
    if (!good || !fit)
      return { shift: null, followed: pairs.length, agreed: fit?.hits.length ?? 0, corners };
    // Corners that moved with the picture are kept for the next step.
    for (const hit of fit.hits) {
      moved[2 * count] = hit.u;
      moved[2 * count + 1] = hit.v;
      count++;
    }
    return {
      shift: rescaled(fit.map, 100 / width, 100 / height),
      followed: pairs.length,
      agreed: fit.hits.length,
      corners,
    };
  }

  return {
    // A picture of the motion size: colour, or `grey` with one byte a pixel.
    step(
      image: { data: Uint8ClampedArray | Uint8Array; width: number; height: number },
      grey = false,
    ): Moved {
      let result: Moved = { shift: null, followed: 0, agreed: 0, corners: new Float32Array(0) };
      if (
        image.width !== width ||
        image.height !== height ||
        image.data.length !== width * height * (grey ? 1 : 4)
      )
        return result;
      if (grey) now.set(image.data);
      else toGray(image.data as Uint8ClampedArray, now);
      if (started && count >= 10) {
        result = track();
        [held, moved] = [moved, held];
      } else count = 0;
      if (count < FEW) count = fillCorners(now, { width, height, cols }, taken, held, count);
      [before, now] = [now, before];
      started = true;
      return result;
    },
  };
}

// The last steps of the camera's motion, by frame number, so a result measured
// on an earlier frame can be carried to the present one. Frames that were never
// measured count as lost.
export function trail(size = 240) {
  const steps: (PlaneMap | null)[] = [],
    numbers: number[] = [];
  let latest = 0;
  return {
    latest: () => latest,
    // Record the step into frame `frame`, which follows the frame recorded before it.
    set(frame: number, shift: PlaneMap | null) {
      // A gap in the numbering is a frame nobody measured: the chain is broken there.
      steps[frame % size] = frame === latest + 1 ? shift : null;
      numbers[frame % size] = frame;
      latest = frame;
    },
    // The map from frame `from` to the latest frame; null when the picture was
    // lost in between or `from` is too old.
    since(from: number): PlaneMap | null {
      if (from > latest || from < 1 || latest - from >= size) return null;
      let map = still;
      for (let frame = from + 1; frame <= latest; frame++) {
        const step = numbers[frame % size] === frame ? steps[frame % size] : null;
        if (!step) return null;
        map = compose(step, map);
      }
      return map;
    },
  };
}
