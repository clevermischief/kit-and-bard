import { describe, expect, it } from "vitest";
import { greyGrid, lookalikeWeights } from "./agreement";
import { follow, target, type Window } from "./follow";
import { referencePoints } from "./keypoints";

interface Picture {
  width: number;
  height: number;
  data: Uint8ClampedArray;
}
function random(seed: number) {
  let state = seed >>> 0;
  return () => {
    state = (Math.imul(state, 1664525) + 1013904223) >>> 0;
    return state / 4294967296;
  };
}
function blank(width: number, height: number, grey = 200): Picture {
  return { width, height, data: new Uint8ClampedArray(width * height * 4).fill(grey) };
}
// Invented artwork: coloured rectangles inside one band of the picture.
function paint(image: Picture, seed: number, top: number, bottom: number) {
  const next = random(seed);
  for (let n = 0; n < 90; n++) {
    const x0 = Math.floor(next() * image.width),
      y0 = Math.floor(top + next() * (bottom - top)),
      w = 4 + Math.floor(next() * 34),
      h = 3 + Math.floor(next() * 26),
      colour = [next() * 255, next() * 255, next() * 255];
    for (let y = y0; y < Math.min(bottom, y0 + h); y++)
      for (let x = x0; x < Math.min(image.width, x0 + w); x++)
        for (let c = 0; c < 3; c++) image.data[4 * (y * image.width + x) + c] = colour[c] ?? 0;
  }
  return image;
}
// Two covers of one series share the top 40% and differ below it.
const cover = (seed: number) => paint(paint(blank(160, 250), 7, 0, 100), seed, 100, 250);
// A camera frame with covers drawn 1.1 times their size, as a follow window shows them.
const SCALE = 1.1,
  FRAME = { width: 420, height: 320 };
function page(cards: { art: Picture; left: number }[]) {
  const scene = blank(FRAME.width, FRAME.height, 120);
  for (const { art, left } of cards)
    for (let y = 0; y < art.height * SCALE; y++)
      for (let x = 0; x < art.width * SCALE; x++)
        for (let c = 0; c < 3; c++) {
          const source =
            art.data[4 * (Math.floor(y / SCALE) * art.width + Math.floor(x / SCALE)) + c] ?? 0;
          scene.data[4 * ((20 + y) * scene.width + left + x) + c] = 30 + 0.6 * source;
        }
  return scene as ImageData;
}
// The whole frame as the window, expecting the card with its left edge at `left`.
function expecting(left: number, wide: boolean): Window {
  const edge = 160 * SCALE;
  return {
    x: 0,
    y: 0,
    width: FRAME.width,
    height: FRAME.height,
    scale: 1,
    wide,
    cx: left + edge / 2,
    cy: 20 + (250 * SCALE) / 2,
    edge,
    reach: (wide ? 0.7 : 0.4) * edge,
  };
}

describe("following a card among look-alikes", () => {
  const own = cover(11),
    sibling = cover(22),
    [weights] = lookalikeWeights([greyGrid(own), greyGrid(sibling)]),
    goal = target(
      { ids: ["own"], anchors: referencePoints(own as ImageData), grid: greyGrid(own) },
      weights,
    );
  it("stays on its own card when a cover of the same series lies beside it", () => {
    const look = follow(
      page([
        { art: sibling, left: 20 },
        { art: own, left: 220 },
      ]),
      expecting(220, true),
      FRAME,
      goal,
    );
    expect(look.found?.distinct).toBeGreaterThan(0.5);
    // Its left edge is at 220 of 420 pixels, not on the neighbour at 20.
    expect(look.found?.corners[0]?.x).toBeCloseTo((100 * 220) / FRAME.width, -1);
  });
  it("does not take the look-alike for its card when only the look-alike is there", () => {
    const look = follow(page([{ art: sibling, left: 220 }]), expecting(220, false), FRAME, goal);
    expect(look.found).toBeNull();
    expect(look.detail).toBeGreaterThan(50);
  });
  it("finds nothing in a blank view", () => {
    const look = follow(
      blank(FRAME.width, FRAME.height, 120) as ImageData,
      expecting(220, false),
      FRAME,
      goal,
    );
    expect(look).toEqual({ found: null, detail: 0 });
  });
});
