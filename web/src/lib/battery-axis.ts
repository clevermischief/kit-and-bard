// The battery chart's condensed time axis: parents look at the battery
// going down or up, not at the hours a player sat off. Each stretch of readings (and the
// forecast) keeps its own time scale; every gap between them, however long, becomes the same
// narrow break, and the empty time before the first reading and after the last is dropped.

export interface Span {
  from: number;
  to: number;
}
/** A break as drawn: where it sits on the chart (0 to width) and the time it stands for. */
export interface Break {
  x: number;
  from: number;
  to: number;
}
export interface Axis {
  x: (at: number) => number;
  at: (x: number) => number;
  breaks: Break[];
}

interface Piece {
  from: number;
  to: number;
  x0: number;
  x1: number;
}

/** The widest a break gets, and the least share of the width the readings keep. */
const BREAK_SHARE = 0.03;
const LIVE_SHARE = 0.6;
/** A stretch shorter than this share of all the reading time still gets this much room. */
const MIN_SHARE = 0.015;

/** Merges overlapping or touching spans, in time order. */
function merged(spans: readonly Span[]): Span[] {
  const out: Span[] = [];
  for (const s of [...spans].sort((a, b) => a.from - b.from)) {
    const last = out.at(-1);
    if (last && s.from <= last.to) last.to = Math.max(last.to, s.to);
    else out.push({ from: s.from, to: Math.max(s.from, s.to) });
  }
  return out;
}

export function condensedAxis(spans: readonly Span[], width: number): Axis {
  const live = merged(spans);
  if (live.length === 0) return { x: () => 0, at: () => 0, breaks: [] };
  const total = live.reduce((sum, s) => sum + (s.to - s.from), 0);
  const weights = live.map((s) => Math.max(s.to - s.from, total * MIN_SHARE, 1));
  const weightSum = weights.reduce((a, b) => a + b, 0);
  const gaps = live.length - 1;
  const gap = gaps === 0 ? 0 : Math.min(width * BREAK_SHARE, (width * (1 - LIVE_SHARE)) / gaps);
  const room = width - gap * gaps;
  const pieces: Piece[] = [];
  let x = 0;
  live.forEach((s, i) => {
    const w = (room * (weights[i] ?? 0)) / weightSum;
    pieces.push({ from: s.from, to: s.to, x0: x, x1: x + w });
    x += w + gap;
  });
  const breaks: Break[] = [];
  for (let i = 1; i < pieces.length; i++) {
    const before = pieces[i - 1],
      after = pieces[i];
    if (before && after)
      breaks.push({ x: (before.x1 + after.x0) / 2, from: before.to, to: after.from });
  }
  return { x: (at) => toX(pieces, at), at: (px) => toTime(pieces, px), breaks };
}

function toX(pieces: readonly Piece[], at: number): number {
  let previous: Piece | undefined;
  for (const p of pieces) {
    if (at <= p.to) {
      if (at >= p.from)
        return p.to === p.from ? p.x0 : p.x0 + ((at - p.from) / (p.to - p.from)) * (p.x1 - p.x0);
      // In the break before this piece: across the break in proportion, so a gap's flat line
      // and its step land inside the break.
      if (!previous) return p.x0;
      return (
        previous.x1 +
        ((at - previous.to) / Math.max(1, p.from - previous.to)) * (p.x0 - previous.x1)
      );
    }
    previous = p;
  }
  return previous?.x1 ?? 0;
}

function toTime(pieces: readonly Piece[], px: number): number {
  let previous: Piece | undefined;
  for (const p of pieces) {
    if (px <= p.x1) {
      if (px >= p.x0)
        return p.x1 === p.x0 ? p.from : p.from + ((px - p.x0) / (p.x1 - p.x0)) * (p.to - p.from);
      if (!previous) return p.from;
      return (
        previous.to +
        ((px - previous.x1) / Math.max(1e-9, p.x0 - previous.x1)) * (p.from - previous.to)
      );
    }
    previous = p;
  }
  return previous?.to ?? 0;
}

/** How long each break stands for, as short text under the chart; a break too close to the last
 *  one labelled (in chart units) is left without. */
export function breakLabels(
  breaks: readonly Break[],
  locale: string,
  minGap = 90,
): { x: number; text: string }[] {
  const unit = (u: "minute" | "hour" | "day") =>
    new Intl.NumberFormat(locale, {
      style: "unit",
      unit: u,
      unitDisplay: "narrow",
      maximumFractionDigits: 0,
    });
  const minute = unit("minute"),
    hour = unit("hour"),
    day = unit("day");
  const lasted = (ms: number) => {
    const minutes = ms / 60000;
    return minutes < 60
      ? minute.format(minutes)
      : minutes < 48 * 60
        ? hour.format(minutes / 60)
        : day.format(minutes / 1440);
  };
  return breaks.reduce<{ x: number; text: string }[]>((shown, b) => {
    const last = shown.at(-1);
    if (!last || b.x - last.x >= minGap) shown.push({ x: b.x, text: lasted(b.to - b.from) });
    return shown;
  }, []);
}
