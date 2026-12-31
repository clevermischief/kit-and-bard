// Every player's battery on one chart: a line per player in its shell colour, then its
// forecast as a dashed line with no range; one player chosen shows its range. Time is
// condensed as on one player's chart, but only where no player has a line: a gap one
// player has while another reads stays at full length. Pure: the component only draws it.
import type { Forecast, PathPoint } from "./api/types.gen";
import { levelAhead } from "./battery-forecast";
import { condensedAxis, type Axis } from "./battery-axis";
import type { Knot, Scale, Stretch } from "./battery-curve";

export interface FleetLine {
  id: string;
  stretches: Stretch[];
  forecast: Forecast | null;
}
export interface FleetWindow {
  from: number;
  now: number;
  to: number;
}

/** The window: the range asked for, then a third as long again ahead for the forecasts. */
export function fleetWindow(now: number, hours: number): FleetWindow {
  const span = hours * 3_600_000;
  return { from: now - span, now, to: now + Math.round(span / 3) };
}

const y = (level: number) => 4 + (100 - level) * 0.92;

/** The time axis: every player's stretches of readings and forecasts kept, and the time when
 *  none of them has a line cut down to a narrow break. */
export function fleetAxis(
  lines: readonly FleetLine[],
  win: FleetWindow,
  width: number,
): { axis: Axis; scale: Scale } {
  const spans = lines.flatMap((line) => {
    const read = line.stretches.map((s) => ({
      from: Math.max(win.from, s.first.at),
      to: s.last.at,
    }));
    const ahead = line.forecast ? clipPath(line.forecast.mid, win.to) : [];
    const first = ahead[0],
      last = ahead.at(-1);
    // The forecast runs on from the line's last reading, so the minutes between them are no break.
    const lastRead = read.at(-1)?.to ?? Infinity;
    return first && last ? [...read, { from: Math.min(first.at, lastRead), to: last.at }] : read;
  });
  const axis = condensedAxis(spans, width);
  return { axis, scale: { x: axis.x, y } };
}

/** The forecast's middle path cut at the window's end, so no line runs off the chart. */
export function clipPath(path: readonly PathPoint[], to: number): PathPoint[] {
  const out: PathPoint[] = [];
  for (const point of path) {
    if (point.at <= to) {
      out.push(point);
      continue;
    }
    const before = out.at(-1);
    if (before && before.at < to) out.push({ at: to, level: levelAhead([before, point], to) });
    break;
  }
  return out;
}

function between(knots: readonly Knot[], at: number): number | null {
  for (let i = 1; i < knots.length; i++) {
    const a = knots[i - 1],
      b = knots[i];
    if (a && b && at >= a.at && at <= b.at)
      return b.at === a.at
        ? b.level
        : a.level + ((b.level - a.level) * (at - a.at)) / (b.at - a.at);
  }
  return knots.length === 1 && knots[0]?.at === at ? knots[0].level : null;
}

/** A player's level at a moment: read, or forecast after the forecast starts; null where the
 *  chart has no line for it. */
export function levelAt(line: FleetLine, at: number): { level: number; ahead: boolean } | null {
  const f = line.forecast;
  const last = f?.mid.at(-1);
  if (f && last && at >= f.from)
    return at <= last.at ? { level: Math.round(levelAhead(f.mid, at)), ahead: true } : null;
  for (const stretch of line.stretches) {
    if (at < stretch.first.at || at > stretch.last.at) continue;
    const level = between(stretch.knots, at);
    if (level !== null) return { level: Math.round(level), ahead: false };
  }
  return null;
}

/** Where a line's name goes: its forecast's last point in the window, else its last reading if
 *  that is recent (a tenth of the range). A name beside an old line would sit far from it. */
export function lineEnd(line: FleetLine, win: FleetWindow): PathPoint | null {
  const ahead = line.forecast ? clipPath(line.forecast.mid, win.to).at(-1) : undefined;
  if (ahead) return ahead;
  const read = line.stretches.at(-1)?.knots.at(-1);
  return read && read.at >= win.now - (win.now - win.from) / 10 ? read : null;
}

/** Name labels beside the line ends, pushed apart to at least gap so none overlap, and kept
 *  between top and bottom. Input and output are in the same units, ordered as given. */
export function spreadLabels(
  ys: readonly number[],
  gap: number,
  top: number,
  bottom: number,
): number[] {
  const order = ys
    .map((y, i) => ({ y: Math.min(bottom, Math.max(top, y)), i }))
    .sort((a, b) => a.y - b.y || a.i - b.i);
  for (let k = 1; k < order.length; k++) {
    const above = order[k - 1],
      here = order[k];
    if (above && here && here.y - above.y < gap) here.y = above.y + gap;
  }
  const over = (order.at(-1)?.y ?? bottom) - bottom;
  if (over > 0) for (const item of order) item.y -= over;
  for (let k = order.length - 2; k >= 0; k--) {
    const here = order[k],
      below = order[k + 1];
    if (here && below && below.y - here.y < gap) here.y = below.y - gap;
  }
  const out = new Array<number>(ys.length);
  for (const item of order) out[item.i] = item.y;
  return out;
}
