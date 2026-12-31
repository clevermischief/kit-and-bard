// The short battery log: 5% steps down and, while charging, up; charging started and
// stopped; turned off and on when known; and each day's low and high. Replaces the list of raw
// readings, which stay in the export.
import { JOIN_UNDER_MS, pairs, type Reading, type Stretch } from "./battery-curve";

export type MilestoneKind =
  "down" | "up" | "charge_start" | "charge_stop" | "off" | "on" | "low" | "high";
export interface Milestone {
  kind: MilestoneKind;
  at: number;
  level: number;
  /** The time is a mid-point between two readings, not a reading's own time. */
  about: boolean;
  /** The day's low or high happened at this line. */
  marks: ("low" | "high")[];
}

/** A break shorter than this may be Wi-Fi or a server restart, not the player turning off. */
export const OFF_AFTER_MS = JOIN_UNDER_MS;
/** A charger topping up a full battery stops and starts again within minutes: one line. */
const TOP_UP_MS = 15 * 60_000;

const ceil5 = (level: number) => Math.ceil(level / 5) * 5;
const floor5 = (level: number) => Math.floor(level / 5) * 5;

interface Marks {
  down: number;
  up: number;
}

function line(kind: MilestoneKind, at: number, level: number, about: boolean): Milestone {
  return { kind, at, level, about, marks: [] };
}

function charging(out: Milestone[], start: boolean, at: number, level: number, about: boolean) {
  const last = out.at(-1);
  if (start && last?.kind === "charge_stop" && at - last.at < TOP_UP_MS) {
    out.pop();
    return;
  }
  out.push(line(start ? "charge_start" : "charge_stop", at, level, about));
}

function pair(a: Reading, b: Reading, marks: Marks, out: Milestone[]) {
  const at = (a.at + b.at) / 2;
  if (a.charging !== null && b.charging !== null && a.charging !== b.charging) {
    charging(out, b.charging, at, b.level, true);
    marks.down = ceil5(b.level);
    marks.up = floor5(b.level);
  }
  if (b.level < a.level && b.charging !== true) {
    for (let m = floor5(a.level - 1); m >= b.level; m -= 5) {
      if (m < marks.down) {
        out.push(line("down", at, m, true));
        marks.down = m;
      }
    }
  } else if (b.level > a.level && b.charging === true) {
    for (let m = ceil5(a.level + 1); m <= b.level; m += 5) {
      if (m > marks.up) {
        out.push(line("up", at, m, true));
        marks.up = m;
      }
    }
  }
}

function dayKey(at: number): string {
  const d = new Date(at);
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
}

function markExtremes(all: readonly Stretch[], out: Milestone[]) {
  const days = new Map<string, { low: Reading; high: Reading }>();
  for (const reading of all.flatMap((s) => s.readings)) {
    const key = dayKey(reading.at),
      day = days.get(key);
    if (!day) {
      days.set(key, { low: reading, high: reading });
      continue;
    }
    if (reading.level < day.low.level) day.low = reading;
    if (reading.level > day.high.level) day.high = reading;
  }
  for (const { low, high } of days.values()) {
    const extremes: ["low" | "high", Reading][] =
      low.level === high.level
        ? [["low", low]]
        : [
            ["low", low],
            ["high", high],
          ];
    for (const [mark, reading] of extremes) {
      const same = out.find((item) => item.at === reading.at);
      if (same) same.marks.push(mark);
      else out.push({ ...line(mark, reading.at, reading.level, false), marks: [mark] });
    }
  }
}

/** The log's lines, newest first. */
export function milestones(all: readonly Stretch[]): Milestone[] {
  const out: Milestone[] = [];
  let prev: Reading | null = null;
  for (const stretch of all) {
    const first = stretch.first;
    if (prev && first.at - prev.at >= OFF_AFTER_MS) {
      out.push(line("off", prev.at, prev.level, false), line("on", first.at, first.level, false));
    }
    if (
      prev &&
      prev.charging !== null &&
      first.charging !== null &&
      prev.charging !== first.charging
    ) {
      charging(out, first.charging, first.at, first.level, false);
    }
    const marks: Marks = { down: ceil5(first.level), up: floor5(first.level) };
    for (const [a, b] of pairs(stretch.readings)) pair(a, b, marks, out);
    prev = stretch.last;
  }
  markExtremes(all, out);
  // Newest first; lines at the same moment keep their order when read oldest first.
  return out
    .map((item, i) => ({ item, i }))
    .sort((a, b) => b.item.at - a.item.at || b.i - a.i)
    .map(({ item }) => item);
}

/** Lines grouped by local day, newest day first. */
export function byDay(lines: readonly Milestone[]): { day: string; lines: Milestone[] }[] {
  const groups: { day: string; lines: Milestone[] }[] = [];
  for (const item of lines) {
    const day = dayKey(item.at),
      last = groups.at(-1);
    if (last?.day === day) last.lines.push(item);
    else groups.push({ day, lines: [item] });
  }
  return groups;
}
