import { describe, expect, it } from "vitest";
import { FULL, SMALL, searchSizes } from "./search-sizes";

const face = (width: number) => ({
  left: 0,
  top: 0,
  right: width,
  bottom: 40,
  corners: [
    { x: 0, y: 0 },
    { x: width, y: 0 },
    { x: width, y: 40 },
    { x: 0, y: 40 },
  ],
});
const found = (size: number, widths: number[]) => ({
  faces: widths.map(face),
  stats: { width: (size * 3) / 4, height: size, points: 0, pixelsMs: 0, featuresMs: 0, matchMs: 0 },
});

describe("live search sizes", () => {
  it("uses the reduced frame while it finds cards", () => {
    const sizes = searchSizes();
    for (let n = 0; n < 5; n++) {
      expect(sizes.next(false)).toBe(SMALL);
      sizes.saw(SMALL, found(SMALL, [30]));
    }
  });
  it("tries the full frame after two empty reduced searches and stays with it for small cards", () => {
    const sizes = searchSizes();
    sizes.saw(sizes.next(false), found(SMALL, []));
    sizes.saw(sizes.next(false), found(SMALL, []));
    expect(sizes.next(false)).toBe(FULL);
    // Cards a tenth of the frame wide: too small for the reduced frame.
    sizes.saw(FULL, found(FULL, [10]));
    expect(sizes.next(false)).toBe(FULL);
    // Brought closer, they are large enough for the reduced frame again.
    sizes.saw(FULL, found(FULL, [30]));
    expect(sizes.next(false)).toBe(SMALL);
  });
  it("looks for small cards every third search once the view is settled", () => {
    const sizes = searchSizes(),
      taken = [1, 2, 3, 4, 5, 6].map(() => {
        const size = sizes.next(true);
        sizes.saw(size, found(size, [30]));
        return size;
      });
    expect(taken).toEqual([SMALL, SMALL, FULL, SMALL, SMALL, FULL]);
  });
});
