// The week of listening as a calendar: one column per day, time of day
// running down, one lane per player. Hours nobody listened in are folded away so the chart only
// spends height on listening. All times are in the server's household time zone.
import type { DailySession, Entry } from "./api/types.gen";

/** One drawn block: part of a session on one day, in minutes after that day's midnight. */
export interface ChartBlock {
  key: string;
  day: string;
  lane: number;
  start: number;
  end: number;
  /** The same span as instants, so a point in the block maps back to a chapter. */
  startMs: number;
  endMs: number;
  row: DailySession;
}

/** A run of hours drawn at full height, or a folded run of quiet hours. Hours are 0-24. */
export type HourBand =
  { kind: "hours"; from: number; to: number } | { kind: "quiet"; from: number; to: number };

const DAY = 1440;

/** The seven dates ending on `last` (YYYY-MM-DD), oldest first. */
export function weekDays(last: string): string[] {
  const end = Date.parse(`${last}T12:00:00Z`);
  return Array.from({ length: 7 }, (_, i) =>
    new Date(end - (6 - i) * 86400000).toISOString().slice(0, 10),
  );
}

/** Splits an instant into its date and minute of the day in one time zone. */
export function zonedClock(timezone: string): (ms: number) => { day: string; minute: number } {
  const format = new Intl.DateTimeFormat("en-CA", {
    timeZone: timezone,
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    hourCycle: "h23",
  });
  return (ms) => {
    const parts = Object.fromEntries(
      format.formatToParts(ms).map((part) => [part.type, part.value]),
    );
    return {
      day: `${parts["year"]}-${parts["month"]}-${parts["day"]}`,
      minute:
        Number(parts["hour"]) * 60 + Number(parts["minute"]) + new Date(ms).getUTCSeconds() / 60,
    };
  };
}

function nextDay(day: string): string {
  return new Date(Date.parse(`${day}T12:00:00Z`) + 86400000).toISOString().slice(0, 10);
}

/** Lays each session on its day and player lane; a session over midnight becomes two blocks. */
export function chartBlocks(
  rows: DailySession[],
  days: string[],
  lanes: string[],
  timezone: string,
): ChartBlock[] {
  const clock = zonedClock(timezone),
    shown = new Set(days),
    blocks: ChartBlock[] = [];
  for (const row of rows) {
    const lane = lanes.indexOf(row.session.entries[0]?.player_id ?? "");
    if (lane < 0) continue;
    const begun = row.session.started_at,
      ended = Math.max(row.session.ended_at, begun);
    const from = clock(begun),
      to = clock(ended);
    const parts =
      from.day === to.day
        ? [{ day: from.day, start: from.minute, end: to.minute, startMs: begun, endMs: ended }]
        : [
            {
              day: from.day,
              start: from.minute,
              end: DAY,
              startMs: begun,
              endMs: begun + (DAY - from.minute) * 60000,
            },
            ...(nextDay(from.day) === to.day
              ? [
                  {
                    day: to.day,
                    start: 0,
                    end: to.minute,
                    startMs: ended - to.minute * 60000,
                    endMs: ended,
                  },
                ]
              : []),
          ];
    parts.forEach((part, i) => {
      if (shown.has(part.day)) blocks.push({ key: `${row.session.id}:${i}`, lane, row, ...part });
    });
  }
  return blocks;
}

/** Hours with any listening stay; quiet runs between them fold; quiet hours at either end go. */
export function hourBands(blocks: ChartBlock[]): HourBand[] {
  const used = Array.from({ length: 24 }, () => false);
  for (const block of blocks) {
    const last = Math.min(23, Math.ceil(block.end / 60) - 1);
    for (
      let hour = Math.floor(block.start / 60);
      hour <= Math.max(last, Math.floor(block.start / 60));
      hour++
    )
      used[hour] = true;
  }
  const first = used.indexOf(true),
    final = used.lastIndexOf(true);
  if (first < 0) return [];
  const bands: HourBand[] = [];
  for (let hour = first; hour <= final;) {
    const kind = used[hour] ? "hours" : "quiet";
    let to = hour;
    while (to <= final && used[to] === used[hour]) to++;
    bands.push({ kind, from: hour, to });
    hour = to;
  }
  return bands;
}

/** Top offset of each band and the total height, given the height of one hour and one fold. */
export function bandLayout(
  bands: HourBand[],
  hour: number,
  fold: number,
): { tops: number[]; height: number } {
  const tops: number[] = [];
  let y = 0;
  for (const band of bands) {
    tops.push(y);
    y += band.kind === "hours" ? (band.to - band.from) * hour : fold;
  }
  return { tops, height: y };
}

/** Where a minute of the day sits on the folded axis; inside a fold it snaps to the fold. */
export function minuteY(
  minute: number,
  bands: HourBand[],
  tops: number[],
  hour: number,
  fold: number,
): number {
  for (const [i, band] of bands.entries()) {
    if (minute > band.to * 60 && i < bands.length - 1) continue;
    const top = tops[i] ?? 0;
    if (band.kind === "quiet") return top + fold / 2;
    return (
      top +
      ((Math.min(Math.max(minute, band.from * 60), band.to * 60) - band.from * 60) / 60) * hour
    );
  }
  return 0;
}

/** The chapter or track covering an instant of a session. */
export function entryAt(entries: Entry[], at: number): Entry | undefined {
  for (let i = entries.length - 1; i >= 0; i--) {
    const entry = entries[i];
    if (entry && entry.started_at <= at && at <= entry.ended_at) return entry;
  }
  return undefined;
}
