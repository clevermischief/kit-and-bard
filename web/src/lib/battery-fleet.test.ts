import { describe, expect, it } from "vitest";
import type { Forecast } from "./api/types.gen";
import type { Stretch } from "./battery-curve";
import {
  clipPath,
  fleetAxis,
  fleetWindow,
  levelAt,
  lineEnd,
  spreadLabels,
  type FleetLine,
} from "./battery-fleet";

const H = 3_600_000;
const now = 100 * H;

function stretch(points: [number, number][]): Stretch {
  const readings = points.map(([at, level]) => ({ at, level, charging: false }));
  const first = readings[0] ?? { at: 0, level: 0, charging: false },
    last = readings.at(-1) ?? first;
  return { readings, knots: readings.map(({ at, level }) => ({ at, level })), first, last };
}

function forecast(mid: [number, number][]): Forecast {
  const path = mid.map(([at, level]) => ({ at, level }));
  const start = path[0] ?? { at: 0, level: 0 },
    end = path.at(-1) ?? start;
  return {
    kind: "playing",
    from: start.at,
    level: start.level,
    target: 0,
    ends: { at: end.at, earliest: end.at, latest: end.at },
    ticks: [],
    mid: path,
    fast: path,
    slow: path,
    learned: true,
    live: 0,
  };
}

describe("every player's battery on one chart", () => {
  it("looks a third of the range ahead", () => {
    expect(fleetWindow(now, 36)).toEqual({ from: now - 36 * H, now, to: now + 12 * H });
  });

  it("cuts out only the time when no player has a line", () => {
    const win = fleetWindow(now, 36);
    const a: FleetLine = {
      id: "a",
      stretches: [
        stretch([
          [now - 30 * H, 90],
          [now - 28 * H, 85],
        ]),
        stretch([
          [now - 4 * H, 80],
          [now, 70],
        ]),
      ],
      forecast: null,
    };
    const b: FleetLine = {
      id: "b",
      stretches: [
        stretch([
          [now - 29 * H, 50],
          [now - 20 * H, 40],
        ]),
      ],
      forecast: forecast([
        [now - 20 * H, 40],
        [now + 40 * H, 0],
      ]),
    };
    const { axis, scale } = fleetAxis([a, b], win, 1000);
    // Nothing before the first reading; the forecast is cut at the window's end.
    expect(scale.x(now - 30 * H)).toBe(0);
    expect(scale.x(win.to)).toBeCloseTo(1000);
    // b's forecast covers a's gap, so no break is drawn there.
    expect(axis.breaks).toEqual([]);
    const { axis: alone } = fleetAxis([a], win, 1000);
    expect(alone.breaks).toHaveLength(1);
    expect(alone.breaks[0]?.from).toBe(now - 28 * H);
    // A forecast that starts minutes after the last reading joins it without a break.
    const late: FleetLine = {
      id: "c",
      stretches: [
        stretch([
          [now - 6 * H, 80],
          [now - 0.05 * H, 70],
        ]),
      ],
      forecast: forecast([
        [now, 70],
        [now + 5 * H, 50],
      ]),
    };
    expect(fleetAxis([late], win, 1000).axis.breaks).toEqual([]);
  });

  it("cuts a long forecast at the window's end", () => {
    const path = [
      { at: now, level: 60 },
      { at: now + 20 * H, level: 40 },
    ];
    expect(clipPath(path, now + 10 * H)).toEqual([
      { at: now, level: 60 },
      { at: now + 10 * H, level: 50 },
    ]);
    expect(clipPath(path, now + 30 * H)).toEqual(path);
  });

  it("reads a level from the line or the forecast, and nothing in a gap", () => {
    const line: FleetLine = {
      id: "p",
      stretches: [
        stretch([
          [now - 10 * H, 90],
          [now - 8 * H, 80],
        ]),
        stretch([
          [now - 2 * H, 70],
          [now, 60],
        ]),
      ],
      forecast: forecast([
        [now, 60],
        [now + 6 * H, 30],
      ]),
    };
    expect(levelAt(line, now - 9 * H)).toEqual({ level: 85, ahead: false });
    expect(levelAt(line, now - 5 * H)).toBeNull();
    expect(levelAt(line, now + 3 * H)).toEqual({ level: 45, ahead: true });
    expect(levelAt(line, now + 7 * H)).toBeNull();
    expect(lineEnd(line, fleetWindow(now, 36))).toEqual({ at: now + 6 * H, level: 30 });
  });

  it("names a player with no forecast at its last reading only if that is recent", () => {
    const old: FleetLine = {
      id: "p",
      stretches: [
        stretch([
          [now - 50 * H, 40],
          [now - 40 * H, 39],
        ]),
      ],
      forecast: null,
    };
    expect(lineEnd(old, fleetWindow(now, 36))).toBeNull();
    expect(lineEnd(old, fleetWindow(now, 720))).toEqual({ at: now - 40 * H, level: 39 });
    const recent: FleetLine = {
      id: "p",
      stretches: [
        stretch([
          [now - 3 * H, 40],
          [now - 2 * H, 39],
        ]),
      ],
      forecast: null,
    };
    expect(lineEnd(recent, fleetWindow(now, 36))).toEqual({ at: now - 2 * H, level: 39 });
  });

  it("spreads labels that would overlap and keeps them on the chart", () => {
    expect(spreadLabels([50, 51, 90], 8, 0, 100)).toEqual([50, 58, 90]);
    expect(spreadLabels([99, 99, 99], 8, 0, 100)).toEqual([84, 92, 100]);
    expect(spreadLabels([10, 60], 8, 0, 100)).toEqual([10, 60]);
  });
});
