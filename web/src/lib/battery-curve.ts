// The battery chart's shape: awake stretches of readings, a smooth line through each
// level change, and a dotted line across the gaps that steps to the next reading. Pure: the
// chart component only draws what this returns.
import type { BatteryReport } from "./api/types.gen";

export interface Reading {
  at: number;
  level: number;
  charging: boolean | null;
}
/** A point the line passes through: a level change, placed halfway between the last reading at
 *  the old level and the first at the new one, or a stretch's first and last reading. */
export interface Knot {
  at: number;
  level: number;
}
export interface Stretch {
  readings: Reading[];
  knots: Knot[];
  first: Reading;
  last: Reading;
}
/** A step the cursor or a finger lands on. */
export type Step =
  | { kind: "level"; at: number; level: number; stretch: number }
  | { kind: "gap"; from: number; to: number; before: number; after: number };

/** Each reading with the one before it, in order. */
export function pairs<T>(list: readonly T[]): [T, T][] {
  const out: [T, T][] = [];
  let previous: T | undefined;
  for (const item of list) {
    if (previous !== undefined) out.push([previous, item]);
    previous = item;
  }
  return out;
}

/** A break shorter than this is drawn as one curve: the log breaks often for a moment (a missed
 *  report, a reconnect), and splitting there turned an evening into a staircase. */
export const JOIN_UNDER_MS = 10 * 60_000;

/** Readings of the report in time order, one per battery receipt, split where the player was
 *  away for JOIN_UNDER_MS or more. */
export function stretches(report: BatteryReport): Stretch[] {
  const out: Stretch[] = [];
  const seen = new Set<string>();
  let current: Reading[] = [];
  for (const sample of report.samples) {
    if (sample.battery === null || sample.battery_at < report.from || sample.battery_at > report.to)
      continue;
    const key = `${sample.session_id}/${sample.battery_at}`;
    if (seen.has(key)) continue;
    seen.add(key);
    const last = current.at(-1);
    if (last && sample.battery_at - last.at >= JOIN_UNDER_MS) {
      pushStretch(out, current);
      current = [];
    }
    if (last && current.length && sample.battery_at <= last.at) continue;
    current.push({ at: sample.battery_at, level: sample.battery, charging: sample.charging });
  }
  pushStretch(out, current);
  return out;
}

function pushStretch(out: Stretch[], readings: Reading[]) {
  const first = readings[0],
    last = readings.at(-1);
  if (!first || !last) return;
  const knots: Knot[] = [{ at: first.at, level: first.level }];
  for (const [before, after] of pairs(readings)) {
    if (after.level !== before.level)
      knots.push({ at: (before.at + after.at) / 2, level: after.level });
  }
  if (last.at > (knots.at(-1)?.at ?? last.at)) knots.push({ at: last.at, level: last.level });
  out.push({ readings, knots, first, last });
}

const get = (list: readonly number[], i: number): number => list[i] ?? 0;

/** Fritsch–Carlson tangents: the curve never goes above or below its neighbouring knots. */
function tangents(xs: readonly number[], ys: readonly number[]): number[] {
  const n = xs.length;
  const slopes = pairs(xs).map(([x0, x1], i) => (get(ys, i + 1) - get(ys, i)) / (x1 - x0));
  const m = xs.map((_, i) => {
    if (i === 0) return get(slopes, 0);
    if (i === n - 1) return get(slopes, n - 2);
    const left = get(slopes, i - 1),
      right = get(slopes, i);
    return left * right <= 0 ? 0 : (left + right) / 2;
  });
  slopes.forEach((d, i) => {
    if (d === 0) {
      m[i] = 0;
      m[i + 1] = 0;
      return;
    }
    const a = get(m, i) / d,
      b = get(m, i + 1) / d,
      s = a * a + b * b;
    if (s > 9) {
      const t = 3 / Math.sqrt(s);
      m[i] = t * a * d;
      m[i + 1] = t * b * d;
    }
  });
  return m;
}

export interface Scale {
  x: (at: number) => number;
  y: (level: number) => number;
}

const fixed = (value: number) => Math.round(value * 100) / 100;

/** The smooth line through a stretch's knots as an SVG path (cubic Bézier segments). */
export function curvePath(knots: readonly Knot[], scale: Scale): string {
  const xs = knots.map((k) => scale.x(k.at)),
    ys = knots.map((k) => scale.y(k.level));
  if (xs.length === 0) return "";
  let path = `M${fixed(get(xs, 0))} ${fixed(get(ys, 0))}`;
  if (xs.length === 1) return `${path}h0.01`;
  const m = tangents(xs, ys);
  pairs(xs).forEach(([x0, x1], i) => {
    const h = x1 - x0,
      y0 = get(ys, i),
      y1 = get(ys, i + 1);
    path += `C${fixed(x0 + h / 3)} ${fixed(y0 + (get(m, i) * h) / 3)} ${fixed(x1 - h / 3)} ${fixed(y1 - (get(m, i + 1) * h) / 3)} ${fixed(x1)} ${fixed(y1)}`;
  });
  return path;
}

/** Across a gap the last level is held flat, then the line steps to the next reading. */
export function gapPath(before: Stretch, after: Stretch, scale: Scale): string {
  const end = before.last,
    start = after.first;
  return `M${fixed(scale.x(end.at))} ${fixed(scale.y(end.level))}H${fixed(scale.x(start.at))}V${fixed(scale.y(start.level))}`;
}

/** Spans of a stretch while the player reported charging, for the shaded band. */
export function chargingSpans(stretch: Stretch): { from: number; to: number }[] {
  const spans: { from: number; to: number }[] = [];
  let open: number | null = stretch.first.charging === true ? stretch.first.at : null;
  for (const [before, reading] of pairs(stretch.readings)) {
    const middle = (before.at + reading.at) / 2;
    if (reading.charging === true && open === null) open = middle;
    if (reading.charging !== true && open !== null) {
      spans.push({ from: open, to: middle });
      open = null;
    }
  }
  if (open !== null) spans.push({ from: open, to: stretch.last.at });
  return spans;
}

/** Every place the cursor can land, in time order: each knot, and each gap between stretches. */
export function steps(all: readonly Stretch[]): Step[] {
  const out: Step[] = [];
  let previous: Stretch | undefined;
  all.forEach((s, index) => {
    if (previous)
      out.push({
        kind: "gap",
        from: previous.last.at,
        to: s.first.at,
        before: previous.last.level,
        after: s.first.level,
      });
    for (const knot of s.knots)
      out.push({ kind: "level", at: knot.at, level: knot.level, stretch: index });
    previous = s;
  });
  return out;
}

/** The step nearest a moment: the gap it falls in, or the closest knot. */
export function stepAt(list: readonly Step[], at: number): number {
  let best = -1,
    distance = Infinity;
  list.forEach((step, i) => {
    if (step.kind === "gap") {
      if (at > step.from && at < step.to) {
        best = i;
        distance = 0;
      }
      return;
    }
    const d = Math.abs(step.at - at);
    if (d < distance) {
      best = i;
      distance = d;
    }
  });
  return best;
}
