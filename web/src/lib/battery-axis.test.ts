import { describe, expect, it } from "vitest";
import { condensedAxis } from "./battery-axis";

const H = 3_600_000;

describe("condensed battery axis", () => {
  it("gives every gap the same narrow break and keeps each stretch's scale", () => {
    // One hour, a ten-hour gap, one hour, a one-hour gap, two hours.
    const axis = condensedAxis(
      [
        { from: 0, to: H },
        { from: 11 * H, to: 12 * H },
        { from: 13 * H, to: 15 * H },
      ],
      1000,
    );
    expect(axis.breaks).toHaveLength(2);
    expect(axis.x(0)).toBe(0);
    expect(axis.x(15 * H)).toBeCloseTo(1000);
    const first = axis.x(H) - axis.x(0),
      second = axis.x(12 * H) - axis.x(11 * H),
      third = axis.x(15 * H) - axis.x(13 * H);
    expect(second).toBeCloseTo(first);
    expect(third).toBeCloseTo(2 * first);
    const longBreak = axis.x(11 * H) - axis.x(H),
      shortBreak = axis.x(13 * H) - axis.x(12 * H);
    expect(longBreak).toBeCloseTo(shortBreak);
    expect(longBreak).toBeCloseTo(30);
  });

  it("maps a place on the chart back to its time, inside a break too", () => {
    const axis = condensedAxis(
      [
        { from: 0, to: H },
        { from: 11 * H, to: 12 * H },
      ],
      1000,
    );
    for (const at of [0, H / 2, H, 6 * H, 11.5 * H, 12 * H])
      expect(axis.at(axis.x(at))).toBeCloseTo(at, -2);
    expect(axis.breaks[0]).toEqual({ x: expect.closeTo(500, 0) as number, from: H, to: 11 * H });
  });

  it("joins spans that touch, such as the forecast after the last reading", () => {
    const axis = condensedAxis(
      [
        { from: 0, to: H },
        { from: H, to: 2 * H },
      ],
      1000,
    );
    expect(axis.breaks).toHaveLength(0);
    expect(axis.x(H)).toBeCloseTo(500);
  });

  it("keeps the readings most of the width however many breaks there are", () => {
    const spans = Array.from({ length: 40 }, (_, i) => ({ from: i * 10 * H, to: i * 10 * H + H }));
    const axis = condensedAxis(spans, 1000);
    const gaps = axis.breaks.reduce(
      (sum, b, i) => sum + (axis.x(spans[i + 1]?.from ?? 0) - axis.x(b.from)),
      0,
    );
    expect(gaps).toBeCloseTo(400);
  });
});
