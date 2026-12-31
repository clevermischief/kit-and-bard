import { describe, expect, it } from "vitest";
import type { BatteryReport, BatterySample } from "./api/types.gen";
import {
  chargingSpans,
  curvePath,
  gapPath,
  stepAt,
  steps,
  stretches,
  type Stretch,
} from "./battery-curve";
import { byDay, milestones, OFF_AFTER_MS } from "./battery-milestones";

const MIN = 60_000;
const T0 = new Date(2026, 10, 19, 18, 0).getTime();

function sample(
  minute: number,
  battery: number,
  session = "a",
  charging = false,
  gap = false,
): BatterySample {
  const at = T0 + minute * MIN;
  return {
    player_id: "p",
    session_id: session,
    at,
    battery,
    charging,
    volume: null,
    battery_at: at,
    charging_at: at,
    volume_at: 0,
    card_id: "",
    card_title: "",
    playback: "",
    card_at: 0,
    playback_at: 0,
    gap_before: gap,
    conditions: {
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
    },
  };
}
function report(samples: BatterySample[]): BatteryReport {
  return {
    config: { revision: 1, enabled: true, retention_days: 365, card_context: false },
    from: T0 - MIN,
    to: T0 + 24 * 60 * MIN,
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
function first(all: Stretch[]): Stretch {
  const s = all[0];
  if (!s) throw new Error("no stretch");
  return s;
}
function second(all: Stretch[]): Stretch {
  const s = all[1];
  if (!s) throw new Error("no second stretch");
  return s;
}
const scale = { x: (at: number) => (at - T0) / MIN, y: (level: number) => 100 - level };

describe("battery curve", () => {
  it("puts a knot halfway into each level change and splits at breaks", () => {
    const all = stretches(
      report([
        sample(0, 17),
        sample(2, 17),
        sample(4, 16),
        sample(6, 16),
        sample(60, 12, "b", false, true),
      ]),
    );
    expect(all).toHaveLength(2);
    expect(first(all).knots).toEqual([
      { at: T0, level: 17 },
      { at: T0 + 3 * MIN, level: 16 },
      { at: T0 + 6 * MIN, level: 16 },
    ]);
    // Across the gap the last level is held, then the line steps to the next reading.
    expect(gapPath(first(all), second(all), scale)).toBe("M6 84H60V88");
  });

  it("never draws the curve above or below its knots", () => {
    const all = stretches(
      report([sample(0, 20), sample(10, 19), sample(11, 15), sample(30, 15), sample(31, 14)]),
    );
    const path = curvePath(first(all).knots, scale);
    const ys = [...path.matchAll(/-?\d+(?:\.\d+)?/g)]
      .map((m) => Number(m[0]))
      .filter((_, i) => i % 2 === 1);
    expect(Math.min(...ys)).toBeGreaterThanOrEqual(80);
    expect(Math.max(...ys)).toBeLessThanOrEqual(86);
  });

  it("finds charging spans and the step under a finger", () => {
    const all = stretches(
      report([
        sample(0, 20),
        sample(2, 20, "a", true),
        sample(10, 25, "a", true),
        sample(12, 25),
        sample(90, 24, "b", false, true),
      ]),
    );
    expect(chargingSpans(first(all))).toEqual([{ from: T0 + MIN, to: T0 + 11 * MIN }]);
    const list = steps(all);
    expect(list[stepAt(list, T0 + 40 * MIN)]).toMatchObject({ kind: "gap", before: 25, after: 24 });
    expect(list[stepAt(list, T0 + 7 * MIN)]).toMatchObject({ kind: "level", level: 25 });
  });
});

describe("battery log", () => {
  it("lists 5% steps once, charging, off and on, and the day's low and high", () => {
    const all = stretches(
      report([
        sample(0, 27),
        sample(5, 26),
        sample(10, 24),
        sample(15, 25),
        sample(20, 24),
        sample(25, 20), // 25 once, then 20
        sample(30 + OFF_AFTER_MS / MIN, 19, "b", false, true),
        sample(45, 18, "b", true),
        sample(52, 26, "b", true),
        sample(58, 26, "b"),
      ]),
    );
    const lines = milestones(all)
      .toReversed()
      .map((m) => `${m.kind}:${m.level}${m.marks.length ? `(${m.marks.join("+")})` : ""}`);
    expect(lines).toEqual([
      "high:27(high)",
      "down:25",
      "down:20",
      "off:20",
      "on:19",
      "charge_start:18",
      "low:18(low)",
      "up:20",
      "up:25",
      "charge_stop:26",
    ]);
    expect(byDay(milestones(all))).toHaveLength(1);
  });

  it("draws a short break as one curve and folds a charger topping up into one line", () => {
    const all = stretches(
      report([sample(0, 30), sample(3, 29, "b", false, true), sample(5, 28, "c", false, true)]),
    );
    expect(all).toHaveLength(1);
    const full = stretches(
      report([
        sample(0, 99, "a", true),
        sample(2, 100, "a", false),
        sample(6, 99, "a", true),
        sample(8, 100, "a", false),
      ]),
    );
    expect(
      milestones(full).filter((m) => m.kind === "charge_start" || m.kind === "charge_stop"),
    ).toHaveLength(1);
  });
});
