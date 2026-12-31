import { describe, expect, it } from "vitest";
import {
  CARD,
  atEdge,
  boxOf,
  coversCard,
  edgeY,
  fillWidth,
  firstPlace,
  heightOf,
  keepOn,
  palette,
  resizeAbout,
  snap,
  widths,
} from "./cover-design";

describe("a picture's place on the card", () => {
  it("starts whole for a square and filling for a picture near the card's shape", () => {
    expect(firstPlace(1)).toEqual({ x: 0.5, y: 0.5, width: 1 });
    expect(boxOf(firstPlace(1), 1, 640, 1014)).toEqual({ x: 0, y: 187, width: 640, height: 640 });
    for (const aspect of [CARD, 600 / 900]) {
      // a finished cover, a paper book's cover
      const place = firstPlace(aspect);
      expect(place.width).toBeCloseTo(fillWidth(aspect));
      expect(coversCard(place, aspect)).toBe(true);
    }
    expect(coversCard(firstPlace(1), 1)).toBe(false);
    expect(heightOf(firstPlace(0.1).width, 0.1)).toBeCloseTo(1); // a tall strip, all of it
  });

  it("settles on an edge or the middle when nearly there", () => {
    expect(snap({ x: 0.49, y: 0.33, width: 1 }, 1)).toEqual({
      x: 0.5,
      y: edgeY("top", { x: 0.5, y: 0, width: 1 }, 1),
      width: 1,
    });
    expect(snap({ x: 0.4, y: 0.42, width: 1 }, 1)).toEqual({ x: 0.4, y: 0.42, width: 1 });
    expect(atEdge("middle", { x: 0.5, y: 0.5, width: 1 }, 1)).toBe(true);
    expect(atEdge("top", { x: 0.5, y: 0.5, width: 1 }, 1)).toBe(false);
  });

  it("never leaves the card or the sizes allowed", () => {
    for (const aspect of [0.05, 0.1, 1, 3, 12]) {
      const { least, most } = widths(aspect);
      expect(least).toBeLessThan(most);
      for (const place of [
        { x: 90, y: -90, width: 500 },
        { x: -90, y: 90, width: 0 },
      ]) {
        const kept = keepOn(place, aspect),
          box = boxOf(kept, aspect, 1, 1);
        expect(kept.width).toBeGreaterThanOrEqual(0.05); // what the server takes
        expect(Math.max(Math.abs(kept.x), Math.abs(kept.y), kept.width)).toBeLessThanOrEqual(20);
        expect(box.x < 1 && box.y < 1 && box.x + box.width > 0 && box.y + box.height > 0).toBe(
          true,
        );
      }
    }
  });

  it("resizes about the point under the fingers", () => {
    expect(resizeAbout({ x: 0.5, y: 0.5, width: 1 }, 2, 0.5, 0.5)).toEqual({
      x: 0.5,
      y: 0.5,
      width: 2,
    });
    expect(resizeAbout({ x: 0.5, y: 0.5, width: 1 }, 2, 0, 0)).toEqual({ x: 1, y: 1, width: 2 });
  });
});

it("offers the picture's own colours, most common first and clearly different", () => {
  const pixels = (n: number, ...rgba: number[]) => Array.from({ length: n }, () => rgba).flat();
  const data = new Uint8ClampedArray([
    ...pixels(5, 10, 20, 200, 255),
    ...pixels(9, 250, 240, 230, 255),
    ...pixels(4, 250, 240, 220, 255),
    ...pixels(20, 1, 1, 1, 0),
  ]);
  expect(palette(data)).toEqual(["#faf0e6", "#0a14c8"]);
});
