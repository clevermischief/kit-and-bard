// The battery ahead: the server's forecast for one player, and the chart geometry for
// its dashed line, likely range and 25/50/75% ticks.
import { record } from "./api";
import type {
  BatteryReport,
  Forecast,
  ForecastCheck,
  ForecastRecord,
  Outlook,
  PathPoint,
  Span,
  Tick,
} from "./api/types.gen";
import type { Scale } from "./battery-curve";

const MAX_PATH = 1000;
const STATES = ["charging", "playing", "idle", "full", "stale", "none"];

function num(value: unknown, min = 0, max = Number.MAX_SAFE_INTEGER): number {
  if (typeof value !== "number" || !Number.isFinite(value) || value < min || value > max)
    throw new Error("invalid_response");
  return value;
}

function list<T>(value: unknown, decode: (item: unknown) => T, max = MAX_PATH): T[] {
  if (!Array.isArray(value) || value.length > max) throw new Error("invalid_response");
  return value.map(decode);
}

function point(value: unknown): PathPoint {
  const row = record(value);
  return { at: num(row["at"], 1), level: num(row["level"], 0, 100) };
}

function span(value: unknown): Span {
  const row = record(value);
  const at = num(row["at"], 1),
    earliest = num(row["earliest"], 1),
    latest = num(row["latest"], 1);
  if (earliest > at || at > latest) throw new Error("invalid_response");
  return { at, earliest, latest };
}

function tick(value: unknown): Tick {
  const row = record(value);
  return { level: num(row["level"], 1, 99), at: num(row["at"], 1) };
}

function check(value: unknown): ForecastCheck {
  const row = record(value);
  const inside = row["inside"];
  if (typeof inside !== "boolean") throw new Error("invalid_response");
  return { at: num(row["at"], 1), off: num(row["off"], -1e6, 1e6), inside };
}

function forecast(value: unknown): Forecast {
  const row = record(value);
  const kind = row["kind"],
    learned = row["learned"];
  if ((kind !== "charging" && kind !== "playing") || typeof learned !== "boolean")
    throw new Error("invalid_response");
  const mid = list(row["mid"], point),
    fast = list(row["fast"], point),
    slow = list(row["slow"], point);
  if (mid.length === 0 || fast.length === 0 || slow.length === 0)
    throw new Error("invalid_response");
  return {
    kind,
    from: num(row["from"], 1),
    level: num(row["level"], 0, 100),
    target: num(row["target"], 0, 100),
    ends: span(row["ends"]),
    ticks: list(row["ticks"], tick, 3),
    mid,
    fast,
    slow,
    learned,
    live: num(row["live"], 0, 1),
  };
}

export function decodeOutlook(value: unknown): Outlook {
  const row = record(value);
  const state = row["state"];
  if (typeof state !== "string" || !STATES.includes(state)) throw new Error("invalid_response");
  const r = record(row["record"]);
  if (typeof r["validated"] !== "boolean") throw new Error("invalid_response");
  const result: ForecastRecord = {
    checks: list(r["checks"], check, 5),
    tolerance: num(r["tolerance"], 0, 1000),
    validated: r["validated"],
  };
  const ahead =
    row["forecast"] === null || row["forecast"] === undefined ? null : forecast(row["forecast"]);
  if ((ahead !== null) !== (state === "charging" || state === "playing"))
    throw new Error("invalid_response");
  return { state, forecast: ahead, record: result };
}

export async function getBatteryOutlook(player: string, signal: AbortSignal): Promise<Outlook> {
  const response = await fetch(`/api/v1/players/${encodeURIComponent(player)}/battery/forecast`, {
    credentials: "same-origin",
    cache: "no-store",
    signal,
  });
  if (!response.ok) throw new Error("battery_request_failed");
  const value: unknown = await response.json();
  return decodeOutlook(value);
}

/** The near view: the report from shortly before the forecast starts, so the forecast
 * takes about two thirds of the width; at least half an hour back. */
export function nearReport(report: BatteryReport, ahead: Forecast): BatteryReport {
  const back = Math.max(30 * 60000, (ahead.ends.latest - ahead.from) / 2);
  const from = Math.max(report.from, Math.min(report.to - 60000, ahead.from - back));
  return { ...report, from, samples: report.samples.filter((s) => s.at >= from) };
}

/** The chart runs on to where the forecast is likely to end, at most two days past the report. */
export function chartEnd(to: number, ahead: Forecast | null): number {
  return ahead ? Math.max(to, Math.min(ahead.ends.latest, to + 48 * 3600000)) : to;
}

const fixed = (value: number) => Math.round(value * 100) / 100;

export function linePath(path: PathPoint[], scale: Scale): string {
  return path
    .map((p, i) => `${i === 0 ? "M" : "L"}${fixed(scale.x(p.at))} ${fixed(scale.y(p.level))}`)
    .join(" ");
}

/** The likely range: out along the fast path and back along the slow one. */
export function bandPath(fast: PathPoint[], slow: PathPoint[], scale: Scale): string {
  const fastEnd = fast.at(-1),
    slowEnd = slow.at(-1);
  if (!fastEnd || !slowEnd) return "";
  // Once one path reaches empty or full, hold that level to the end of the other path.
  // A diagonal between unequal endpoints would imply a recharge during discharge.
  const end = Math.max(fastEnd.at, slowEnd.at);
  const untilEnd = (path: PathPoint[], last: PathPoint) =>
    last.at === end ? path : [...path, { at: end, level: last.level }];
  const out = linePath(untilEnd(fast, fastEnd), scale);
  const back = untilEnd(slow, slowEnd)
    .toReversed()
    .map((p) => `L${fixed(scale.x(p.at))} ${fixed(scale.y(p.level))}`)
    .join(" ");
  return `${out} ${back} Z`;
}

/** The likely level at a time ahead, in a straight line between path points. */
export function levelAhead(path: PathPoint[], at: number): number {
  let previous: PathPoint | undefined;
  for (const p of path) {
    if (p.at >= at) {
      if (!previous || p.at === previous.at) return p.level;
      return (
        previous.level + ((p.level - previous.level) * (at - previous.at)) / (p.at - previous.at)
      );
    }
    previous = p;
  }
  return previous?.level ?? 0;
}

/** Whether the likely path gets to its target before the forecast's two-day horizon. */
export function reaches(ahead: Forecast): boolean {
  const last = ahead.mid[ahead.mid.length - 1];
  return last !== undefined && Math.abs(last.level - ahead.target) < 0.01;
}

/** How many of the record's checks came within its tolerance. */
export function closeChecks(r: ForecastRecord): number {
  return r.checks.filter((c) => Math.abs(c.off) <= r.tolerance).length;
}
