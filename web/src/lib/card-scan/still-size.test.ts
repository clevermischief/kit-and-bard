import { expect, it } from "vitest";
import { shortEdge } from "./still-size";

it("measures the short side in artwork analysis pixels, without enlarging small input", () => {
  const crop = { left: 0, top: 0, right: 12.5, bottom: 50 };
  expect(shortEdge(crop, { width: 2560, height: 1600 })).toBe(160);
  expect(shortEdge(crop, { width: 640, height: 400 })).toBe(80);
});

it("measures a tilted front from its four corners", () => {
  const crop = {
    left: 0,
    top: 0,
    right: 30,
    bottom: 36,
    corners: [
      { x: 0, y: 8 },
      { x: 6, y: 0 },
      { x: 30, y: 18 },
      { x: 24, y: 26 },
    ],
  };
  expect(shortEdge(crop, { width: 1000, height: 1000 })).toBeCloseTo(100);
});
