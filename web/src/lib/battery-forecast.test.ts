import { describe, expect, it } from "vitest";
import {
  bandPath,
  chartEnd,
  closeChecks,
  decodeOutlook,
  levelAhead,
  reaches,
} from "./battery-forecast";

const path = (from: number, to: number) => [
  { at: 1000, level: from },
  { at: 2000, level: (from + to) / 2 },
  { at: 3000, level: to },
];
const charging = {
  state: "charging",
  forecast: {
    kind: "charging",
    from: 1000,
    level: 40,
    target: 97,
    ends: { at: 3000, earliest: 2500, latest: 3600 },
    ticks: [
      { level: 50, at: 1500 },
      { level: 75, at: 2200 },
    ],
    mid: path(40, 97),
    fast: path(40, 97),
    slow: path(40, 90),
    learned: false,
    live: 0.5,
  },
  record: {
    checks: [
      { at: 10, off: 4, inside: true },
      { at: 20, off: -30, inside: false },
    ],
    tolerance: 15,
    validated: false,
  },
};

describe("battery forecast", () => {
  it("decodes a forecast and refuses one that does not match its state", () => {
    const outlook = decodeOutlook(charging);
    expect(outlook.forecast?.ends.at).toBe(3000);
    expect(closeChecks(outlook.record)).toBe(1);
    expect(() => decodeOutlook({ ...charging, state: "idle" })).toThrow();
    expect(() =>
      decodeOutlook({
        ...charging,
        forecast: { ...charging.forecast, ends: { at: 3000, earliest: 3500, latest: 3600 } },
      }),
    ).toThrow();
    expect(
      decodeOutlook({
        state: "idle",
        forecast: null,
        record: { checks: [], tolerance: 0, validated: false },
      }).forecast,
    ).toBeNull();
  });

  it("reads the likely level ahead and knows whether it gets there", () => {
    const outlook = decodeOutlook(charging);
    expect(levelAhead(path(40, 100), 1500)).toBe(55);
    expect(levelAhead(path(40, 100), 9000)).toBe(100);
    expect(outlook.forecast && reaches(outlook.forecast)).toBe(true);
  });

  it("runs the chart to the latest likely end, at most two days on", () => {
    const ahead = decodeOutlook(charging).forecast;
    expect(chartEnd(2000, ahead)).toBe(3600);
    expect(chartEnd(5000, ahead)).toBe(5000);
    expect(chartEnd(2000, null)).toBe(2000);
  });

  it("draws the range out along one path and back along the other", () => {
    const scale = { x: (at: number) => at / 10, y: (level: number) => 100 - level };
    expect(bandPath(path(40, 60), path(40, 50), scale)).toBe(
      "M100 60 L200 50 L300 40 L300 50 L200 55 L100 60 Z",
    );
  });

  it("keeps the lower edge empty when the slow discharge still has power at the horizon", () => {
    const fast = [
      { at: 1, level: 70 },
      { at: 3, level: 0 },
    ];
    const slow = [
      { at: 1, level: 70 },
      { at: 5, level: 10 },
    ];
    expect(bandPath(fast, slow, { x: (at) => at, y: (level) => level })).toBe(
      "M1 70 L3 0 L5 0 L5 10 L1 70 Z",
    );
  });
});

describe("near view", () => {
  it("starts shortly before the forecast and keeps the readings since", async () => {
    const { nearReport } = await import("./battery-forecast");
    const ahead = decodeOutlook(charging).forecast;
    if (!ahead) throw new Error("no forecast");
    const sample = (at: number) => ({ at }) as never;
    const report = {
      config: { revision: 1, enabled: true, retention_days: 30, card_context: false },
      samples: [sample(0), sample(900)],
      summary: {} as never,
      from: 0,
      to: 1200,
    };
    const near = nearReport({ ...report, from: -10_000_000 }, ahead);
    expect(near.from).toBe(1000 - 30 * 60000);
    expect(nearReport(report, ahead).from).toBe(0);
    expect(near.samples.length).toBe(2);
  });
});
