import { describe, expect, it } from "vitest";
import type { BatteryConditions, BatteryReport, BatterySample, Entry } from "./api/types.gen";
import { levelAt, periods } from "./battery-advanced";
import { stretches } from "./battery-curve";

const MIN = 60_000;
const T0 = new Date(2026, 10, 19, 19, 0).getTime();
const none: BatteryConditions = {
  day_mode: null,
  streaming: null,
  sleep_timer: null,
  headphones: null,
  bluetooth: null,
  nightlight: null,
  day_bright: null,
  night_bright: null,
  dim_timeout: null,
  shutdown_timeout: null,
  conditions_at: 0,
};

function sample(
  minute: number,
  battery: number,
  volume: number | null,
  conditions: Partial<BatteryConditions> = {},
): BatterySample {
  const at = T0 + minute * MIN;
  return {
    player_id: "p",
    session_id: "s",
    at,
    battery,
    charging: false,
    volume,
    battery_at: at,
    charging_at: at,
    volume_at: volume === null ? 0 : at,
    card_id: "",
    card_title: "",
    playback: "",
    card_at: 0,
    playback_at: 0,
    gap_before: false,
    conditions: { ...none, ...conditions },
  };
}
function report(samples: BatterySample[]): BatteryReport {
  return {
    config: { revision: 1, enabled: true, retention_days: 365, card_context: false },
    from: T0 - MIN,
    to: T0 + 300 * MIN,
    samples,
    summary: {
      samples: samples.length,
      battery_readings: samples.length,
      charging_readings: samples.length,
      gaps: 0,
      paired_observation_ms: 0,
      uncovered_ms: 0,
    },
  };
}
function entry(card: string, from: number, to: number): Entry {
  return {
    id: card + from,
    player_id: "p",
    card_id: card,
    chapter_key: "",
    track_key: "",
    chapter_title: "",
    track_title: "",
    started_at: T0 + from * MIN,
    ended_at: T0 + to * MIN,
    player_name: "",
    card_title: card,
    inspectable: true,
    cover_url: "",
    icon_url: "",
    chapter_label: "",
  };
}

describe("advanced battery periods", () => {
  it("starts a period when the card, volume or night light changes, not on chapters or missing fields", () => {
    const r = report([
      sample(0, 50, 31, { day_mode: false, nightlight: true, night_bright: 40 }),
      sample(5, 49, 31),
      sample(10, 48, 31, { nightlight: true }),
      sample(15, 47, 50, { nightlight: true }),
      sample(20, 46, 50),
      sample(25, 45, 50, { nightlight: false }),
      sample(30, 42, 50, { nightlight: false }),
    ]);
    // Two chapters of one card, 3 s apart, are one listen.
    const entries = [entry("Boxcar", 2, 8), entry("Boxcar", 8.05, 20)];
    const list = periods(r, stretches(r), entries);
    const on = list.flatMap((p) =>
      p.kind === "on"
        ? [[Math.round((p.from - T0) / MIN), p.state.card, p.state.volume, p.state.nightlight]]
        : [],
    );
    expect(on).toEqual([
      [0, "", 5, true],
      [2, "Boxcar", 5, true],
      [15, "Boxcar", 8, true],
      [20, "", 8, true],
      [25, "", 8, false],
    ]);
    const first = list[0];
    expect(first?.kind === "on" && first.state.brightness).toBe(40);
  });

  it("shows off time between awake stretches and a rate only over 20 minutes", () => {
    const r = report([
      sample(0, 60, 31),
      sample(8, 58, 31),
      sample(16, 56, 31),
      sample(24, 55, 31),
      sample(30, 54, 31),
      sample(100, 50, 31),
      sample(105, 50, 31),
    ]);
    const list = periods(r, stretches(r), []);
    expect(list.map((p) => p.kind)).toEqual(["on", "off", "on"]);
    const first = list[0];
    expect(first?.kind === "on" && first.rate).toBe(12);
    const last = list[2];
    expect(last?.kind === "on" && last.rate).toBeNull();
  });

  it("shows streaming only for a reading taken during the matching stream track", () => {
    const r = report(
      [0, 3, 5, 6, 8, 10, 12, 14].map((minute) =>
        sample(minute, 80, 31, { streaming: minute === 6 ? null : minute !== 8 }),
      ),
    );
    const entries = [
      entry("Audio book", 0, 2),
      { ...entry("Mixed card", 2, 4), track_key: "radio", stream_track: true },
      entry("Mixed card", 4, 5),
      { ...entry("Mixed card", 5, 11), track_key: "radio", stream_track: true },
      entry("Audio book", 12, 13),
    ];
    const list = periods(r, stretches(r), entries);
    expect(
      list.flatMap((p) =>
        p.kind === "on" ? [[(p.from - T0) / MIN, p.state.card, p.state.streaming]] : [],
      ),
    ).toEqual([
      [0, "Audio book", false],
      [2, "Mixed card", false],
      [3, "Mixed card", true],
      [4, "Mixed card", false],
      [5, "Mixed card", true],
      [6, "Mixed card", false],
      [10, "Mixed card", true],
      [11, "", false],
      [12, "Audio book", false],
      [13, "", false],
    ]);
  });

  it("reads the level off the smooth line's knots", () => {
    const r = report([
      sample(0, 20, null),
      sample(9, 20, null),
      sample(11, 18, null),
      sample(12, 18, null),
    ]);
    const [s] = stretches(r);
    // Knots: 20% at 0, 18% at 10 min (halfway into the drop): 5 min is halfway between.
    expect(s && levelAt(s, T0 + 5 * MIN)).toBeCloseTo(19);
  });
});
