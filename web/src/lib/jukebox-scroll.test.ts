import { describe, expect, it } from "vitest";
import { rowsOf, scrollEnds, turnTarget, type Row } from "./jukebox-scroll";

// Rows 100 px tall with 10 px between them: 0-100, 110-210, 220-320, ...
const rows: Row[] = Array.from({ length: 10 }, (_, index) => ({
  top: index * 110,
  bottom: index * 110 + 100,
}));
const max = 1090 - 250;

describe("rowsOf", () => {
  it("puts tiles with the same top edge in one row", () => {
    expect(
      rowsOf([
        { top: 110, bottom: 200 },
        { top: 0, bottom: 90 },
        { top: 1, bottom: 100 },
        { top: 110, bottom: 210 },
      ]),
    ).toEqual([
      { top: 0, bottom: 100 },
      { top: 110, bottom: 210 },
    ]);
  });
});

describe("turnTarget", () => {
  it("brings the first row not fully shown to the top", () => {
    // Showing 0-250: rows 0 and 1 are whole, row 2 (220-320) is cut, so it goes to the top.
    expect(turnTarget(rows, { top: 0, height: 250, max }, 1)).toBe(212);
    // From there rows 2 and 3 show whole (220-430 within 212-462); row 4 is cut.
    expect(turnTarget(rows, { top: 212, height: 250, max }, 1)).toBe(432);
  });

  it("goes back a screen so the old top row ends at the bottom", () => {
    expect(turnTarget(rows, { top: 432, height: 250, max }, -1)).toBe(212);
    expect(turnTarget(rows, { top: 212, height: 250, max }, -1)).toBe(0);
  });

  it("stops at the ends", () => {
    expect(turnTarget(rows, { top: max, height: 250, max }, 1)).toBe(max);
    expect(turnTarget(rows, { top: 0, height: 250, max }, -1)).toBe(0);
  });

  it("passes a row taller than the area a screen at a time", () => {
    const tall: Row[] = [
      { top: 0, bottom: 600 },
      { top: 610, bottom: 700 },
    ];
    expect(turnTarget(tall, { top: 0, height: 250, max: 450 }, 1)).toBe(250);
    expect(turnTarget(tall, { top: 300, height: 250, max: 450 }, -1)).toBe(50);
  });
});

describe("scrollEnds", () => {
  it("is at the end only once every tile is in", () => {
    expect(scrollEnds({ top: 0, height: 250, max }, true)).toEqual({ start: true, end: false });
    expect(scrollEnds({ top: max, height: 250, max }, false)).toEqual({ start: false, end: false });
    expect(scrollEnds({ top: max, height: 250, max }, true)).toEqual({ start: false, end: true });
  });
});
