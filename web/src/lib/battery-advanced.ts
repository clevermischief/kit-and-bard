// The Advanced battery view: periods in which nothing that uses power changed. A new
// period starts when the card or playing changes (from History), or the volume, charging,
// night light, headphones, Bluetooth, streaming, sleep timer, day or night, or the display
// settings change (from the battery readings). Skips and rewinds are not changes.
import type { BatteryReport, BatterySample, Entry } from "./api/types.gen";
import type { Stretch } from "./battery-curve";

export interface PowerState {
  card: string; // card title while one played, "" while nothing did
  volume: number | null; // step of 16
  charging: boolean | null;
  dayMode: boolean | null;
  nightlight: boolean | null;
  headphones: boolean | null;
  bluetooth: boolean | null;
  streaming: boolean;
  sleepTimer: boolean | null;
  brightness: number | null; // the display setting for the current mode
  dimAfter: number | null; // seconds
}
export type Period =
  | {
      kind: "on";
      from: number;
      to: number;
      start: number;
      end: number;
      rate: number | null;
      state: PowerState;
    }
  | { kind: "off"; from: number; to: number; before: number; after: number };

/** A rate is only worth showing over this long: whole-percent readings are too coarse below. */
export const RATE_AFTER_MS = 20 * 60_000;
/** Chapters of one card a few seconds apart are one listen, not a stop and start. */
const SAME_LISTEN_MS = 60_000;

/** The level the smooth line passes through at a moment (straight between its knots). */
export function levelAt(stretch: Stretch, at: number): number {
  let before = stretch.knots[0];
  for (const knot of stretch.knots) {
    if (knot.at > at) {
      if (!before || knot.at === before.at) return knot.level;
      return (
        before.level + ((knot.level - before.level) * (at - before.at)) / (knot.at - before.at)
      );
    }
    before = knot;
  }
  return before?.level ?? 0;
}

interface Listen {
  from: number;
  to: number;
  cardId: string;
  title: string;
  streams: Entry[];
}

function listens(entries: readonly Entry[]): Listen[] {
  const out: Listen[] = [];
  for (const entry of [...entries].sort((a, b) => a.started_at - b.started_at)) {
    let listen = out.at(-1);
    if (
      listen &&
      listen.cardId === entry.card_id &&
      entry.started_at - listen.to < SAME_LISTEN_MS
    ) {
      listen.to = Math.max(listen.to, entry.ended_at);
    } else {
      listen = {
        from: entry.started_at,
        to: entry.ended_at,
        cardId: entry.card_id,
        title: entry.card_title || entry.card_id,
        streams: [],
      };
      out.push(listen);
    }
    if (entry.stream_track) listen.streams.push(entry);
  }
  return out;
}

function playbackAt(
  list: readonly Listen[],
  sample: BatterySample,
  at: number,
): Pick<PowerState, "card" | "streaming"> {
  const listen = list.find((l) => l.from <= at && at < l.to);
  const streaming =
    sample.conditions.streaming === true &&
    !!listen?.streams.some((e) => e.started_at <= sample.at && at < e.ended_at);
  return { card: listen?.title ?? "", streaming };
}

function fromSample(
  sample: BatterySample,
  previous: PowerState | null,
  playback: Pick<PowerState, "card" | "streaming">,
): PowerState {
  const c = sample.conditions;
  // Settings can carry forward within an awake period. The streaming flag belongs to playback.
  const keep = <T>(value: T | null, old: T | null | undefined): T | null => value ?? old ?? null;
  const dayMode = keep(c.day_mode, previous?.dayMode);
  const brightness = dayMode === null ? null : dayMode ? c.day_bright : c.night_bright;
  return {
    ...playback,
    volume:
      sample.volume === null ? (previous?.volume ?? null) : Math.round((sample.volume * 16) / 100),
    charging: keep(sample.charging, previous?.charging),
    dayMode,
    nightlight: keep(c.nightlight, previous?.nightlight),
    headphones: keep(c.headphones, previous?.headphones),
    bluetooth: keep(c.bluetooth, previous?.bluetooth),
    sleepTimer: keep(c.sleep_timer, previous?.sleepTimer),
    brightness: keep(brightness, previous?.brightness),
    dimAfter: keep(c.dim_timeout, previous?.dimAfter),
  };
}

const same = (a: PowerState, b: PowerState) =>
  (Object.keys(a) as (keyof PowerState)[]).every((key) => a[key] === b[key]);

function periodsIn(
  stretch: Stretch,
  samples: readonly BatterySample[],
  played: readonly Listen[],
): Period[] {
  const from = stretch.first.at,
    to = stretch.last.at;
  const inside = samples.filter((s) => s.at >= from && s.at <= to);
  // A stream badge starts at a reading within the track and ends by the end of that track,
  // even when the next chapter is on the same card and there is no intervening reading.
  const boundaries = played.flatMap((l) => [l.from, l.to, ...l.streams.map((e) => e.ended_at)]);
  const moments = [
    ...new Set([...inside.map((s) => s.at), ...boundaries.filter((t) => t > from && t < to)]),
  ].sort((a, b) => a - b);
  const out: Period[] = [];
  let state: PowerState | null = null,
    start = from,
    reading = -1;
  for (const at of moments) {
    while (reading + 1 < inside.length && (inside[reading + 1]?.at ?? Infinity) <= at) reading++;
    const sample = inside[reading];
    if (!sample) continue;
    const next = fromSample(sample, state, playbackAt(played, sample, at));
    if (state && !same(state, next)) {
      out.push(period(stretch, start, at, state));
      start = at;
    }
    state = next;
  }
  // A change at the very last reading would leave an empty period: it is dropped.
  if (state && (to > start || out.length === 0))
    out.push(period(stretch, start, Math.max(to, start), state));
  return out;
}

function period(stretch: Stretch, from: number, to: number, state: PowerState): Period {
  const start = levelAt(stretch, from),
    end = levelAt(stretch, to);
  const rate =
    to - from >= RATE_AFTER_MS && state.charging !== true
      ? (start - end) / ((to - from) / 3_600_000)
      : null;
  return {
    kind: "on",
    from,
    to,
    start: Math.round(start),
    end: Math.round(end),
    rate: rate === null ? null : Math.round(rate * 10) / 10,
    state,
  };
}

/** The periods of a report, oldest first, with the time between awake stretches as "off". */
export function periods(
  report: BatteryReport,
  all: readonly Stretch[],
  entries: readonly Entry[],
): Period[] {
  const played = listens(entries);
  const out: Period[] = [];
  let previous: Stretch | undefined;
  for (const stretch of all) {
    if (previous)
      out.push({
        kind: "off",
        from: previous.last.at,
        to: stretch.first.at,
        before: previous.last.level,
        after: stretch.first.level,
      });
    out.push(...periodsIn(stretch, report.samples, played));
    previous = stretch;
  }
  return out;
}
