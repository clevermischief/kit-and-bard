import { describe, expect, it } from "vitest";
import {
  affineOf,
  compose,
  move,
  planeOf,
  rescaled,
  sound,
  still,
  type Match,
  type PlaneMap,
} from "./quad";

const spots = [
  { x: 0, y: 0 },
  { x: 160, y: 0 },
  { x: 160, y: 250 },
  { x: 0, y: 250 },
  { x: 40, y: 90 },
  { x: 120, y: 200 },
  { x: 75, y: 30 },
  { x: 20, y: 180 },
];
const matched = (map: PlaneMap): Match[] =>
  spots.map((p) => ({ ...p, u: move(map, p).x, v: move(map, p).y }));
const close = (a: { x: number; y: number }, b: { x: number; y: number }) =>
  Math.hypot(a.x - b.x, a.y - b.y) < 1e-6;

describe("plane maps", () => {
  const tilted: PlaneMap = [1.4, 0.1, 30, -0.2, 1.3, 60, 0.0004, 0.0002, 1],
    slanted: PlaneMap = [1.2, 0.3, 12, -0.1, 0.9, 40, 0, 0, 1];
  it("recovers a tilted view from matched points", () => {
    const fit = planeOf(matched(tilted));
    expect(fit && spots.every((p) => close(move(fit, p), move(tilted, p)))).toBe(true);
  });
  it("recovers an affine view and refuses too few points", () => {
    const fit = affineOf(matched(slanted));
    expect(fit && spots.every((p) => close(move(fit, p), move(slanted, p)))).toBe(true);
    expect(affineOf(matched(slanted).slice(0, 2))).toBeNull();
    expect(planeOf(matched(tilted).slice(0, 3))).toBeNull();
  });
  it("chains maps in order and keeps a map through a change of units", () => {
    const both = compose(tilted, slanted),
      p = { x: 33, y: 71 };
    expect(close(move(both, p), move(tilted, move(slanted, p)))).toBe(true);
    expect(close(move(compose(still, tilted), p), move(tilted, p))).toBe(true);
    const percent = rescaled(tilted, 100 / 640, 100 / 480),
      there = move(tilted, p);
    expect(
      close(move(percent, { x: (p.x * 100) / 640, y: (p.y * 100) / 480 }), {
        x: (there.x * 100) / 640,
        y: (there.y * 100) / 480,
      }),
    ).toBe(true);
  });
  it("tells a card-like outline from a folded or collapsed one", () => {
    const card = spots.slice(0, 4);
    expect(sound(card)).toBe(true);
    expect(sound(card.map((p) => move(tilted, p)))).toBe(true);
    expect(sound([card[0], card[2], card[1], card[3]].flatMap((p) => (p ? [p] : [])))).toBe(false);
    expect(
      sound([
        { x: 0, y: 0 },
        { x: 160, y: 0 },
        { x: 90, y: 250 },
        { x: 80, y: 250 },
      ]),
    ).toBe(false);
  });
});
