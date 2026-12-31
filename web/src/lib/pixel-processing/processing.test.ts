import { describe, expect, it } from "vitest";
import type { Picture } from "../pixel-resample";
import { lab } from "./colour";
import { compare, dominant } from "./convert";
import { cropBounds, fitSubject, subjectBounds } from "./fit";
import { fixture, fixtures } from "./fixtures";
import { applyMask, brushMask, fullMask, removeConnected } from "./mask";
import { learnPalette, quantize } from "./palette";

function picture(width: number, pixels: number[][]): Picture {
  return { width, height: pixels.length / width, data: new Uint8ClampedArray(pixels.flat()) };
}
const white = [255, 255, 255, 255],
  red = [220, 30, 10, 255],
  clear = [100, 20, 0, 0];

describe("background masks", () => {
  it("removes only a four-way connected region, preserving an enclosed matching colour", () => {
    const src = picture(5, [
      white,
      white,
      white,
      white,
      white,
      white,
      red,
      red,
      red,
      white,
      white,
      red,
      white,
      red,
      white,
      white,
      red,
      red,
      red,
      white,
      white,
      white,
      white,
      white,
      white,
    ]);
    const mask = fullMask(src),
      before = mask.slice();
    const removed = removeConnected(src, mask, { x: 0, y: 0 }, 0);
    expect(removed.filter((v) => v === 0)).toHaveLength(16);
    expect(removed[12]).toBe(255);
    expect(mask).toEqual(before);
    expect(removeConnected(src, removed, { x: 2, y: 2 }, 0)[12]).toBe(0);
  });

  it("compares to the seed so tolerance cannot creep along a gradient", () => {
    const src = picture(5, [
      white,
      [235, 235, 235, 255],
      [210, 210, 210, 255],
      [180, 180, 180, 255],
      red,
    ]);
    const out = removeConnected(src, fullMask(src), { x: 0, y: 0 }, 8);
    expect(Array.from(out)).toEqual([0, 0, 255, 255, 255]);
  });

  it("restores original alpha and has no gaps along a fast brush stroke", () => {
    const src = picture(
      8,
      Array.from({ length: 8 }, () => [220, 20, 10, 128]),
    );
    const erased = brushMask(src, fullMask(src), {
      from: { x: 0, y: 0 },
      to: { x: 7, y: 0 },
      radius: 1,
      restore: false,
    });
    expect(Array.from(applyMask(src, erased).data)).toEqual(Array(32).fill(0));
    const restored = brushMask(src, erased, {
      from: { x: 0, y: 0 },
      to: { x: 7, y: 0 },
      radius: 1,
      restore: true,
    });
    expect(applyMask(src, restored)).toEqual(src);
  });

  it("never invents colour at a fully transparent pixel and validates work limits", () => {
    const src = picture(1, [clear]);
    expect(Array.from(applyMask(src, fullMask(src)).data)).toEqual([0, 0, 0, 0]);
    expect(() => fullMask({ width: 257, height: 1, data: new Uint8ClampedArray(1028) })).toThrow();
    expect(() => removeConnected(src, new Uint8Array(), { x: 0, y: 0 }, 1)).toThrow();
    expect(() => removeConnected(src, fullMask(src), { x: -1, y: 0 }, 1)).toThrow();
    expect(() => removeConnected(src, fullMask(src), { x: 0, y: 0 }, NaN)).toThrow();
  });
});

describe("subject fitting", () => {
  it("retains disconnected details and centres with explicit padding", () => {
    const f = fixture(4, 0),
      src = applyMask(f.picture, f.truth);
    const bounds = subjectBounds(src);
    expect(bounds?.x).toBe(37);
    expect(bounds?.y).toBe(22);
    expect(bounds?.width).toBe(65);
    const fitted = fitSubject(src, 2);
    expect(Array.from(fitted.slice(0, 16 * 2 * 4))).toEqual(Array(128).fill(0));
    expect(fitted.some((v) => v > 0)).toBe(true);
  });

  it("accepts fixed animation bounds and empty frames without changing the frame size", () => {
    const src = picture(4, [clear, red, clear, clear]);
    const bounds = { x: 0, y: 0, width: 4, height: 1 };
    expect(subjectBounds(src)).toEqual({ x: 1, y: 0, width: 1, height: 1 });
    expect(fitSubject(src, 0, bounds)).toHaveLength(1024);
    expect(fitSubject(picture(1, [clear]))).toEqual(new Uint8ClampedArray(1024));
    expect(() => cropBounds(src, { x: 1, y: 0, width: 4, height: 1 })).toThrow();
    expect(() => fitSubject(src, -1)).toThrow();
  });
});

describe("perceptual palette and conversion", () => {
  it("converts known Oklab values", () => {
    expect(lab(0, 0, 0)).toEqual([0, 0, 0]);
    expect(lab(255, 255, 255)[0]).toBeCloseTo(1, 6);
    expect(lab(255, 0, 0)[0]).toBeCloseTo(0.627955, 5);
  });

  it("learns a bounded deterministic palette, ignoring hidden transparent colours", () => {
    const src = picture(2, [red, white, clear, [0, 200, 0, 0]]);
    const palette = learnPalette([src], 8);
    expect(palette).toEqual([
      [220, 30, 10],
      [255, 255, 255],
    ]);
    expect(learnPalette([src], 8)).toEqual(palette);
    expect(learnPalette([picture(1, [clear])], 4)).toEqual([]);
    expect(() => learnPalette([src], 256)).toThrow();
    expect(() => quantize(src, [])).toThrow();
  });

  it("votes for a representative source colour rather than inventing a mixed edge", () => {
    const blue = [0, 0, 255, 255],
      src = picture(3, [red, red, blue]);
    const out = dominant(
      src,
      [
        [220, 30, 10],
        [0, 0, 255],
      ],
      1,
    );
    expect(Array.from(out)).toEqual(red);
    expect(
      Array.from(
        dominant(
          picture(2, [red, [0, 0, 255, 1]]),
          [
            [220, 30, 10],
            [0, 0, 255],
          ],
          1,
        ),
      ),
    ).toEqual([220, 30, 10, 128]);
  });

  it("uses a shared palette across distinct animation frames", () => {
    const a = picture(2, [red, white]),
      b = picture(2, [white, red]);
    const palette = learnPalette([a, b], 4);
    expect(palette).toHaveLength(2);
    expect(Array.from(quantize(a, palette).data)).toEqual(Array.from(a.data));
    expect(Array.from(quantize(b, palette).data)).toEqual(Array.from(b.data));
  });

  it("limits output colours across all fixtures and normalizes transparent pixels", () => {
    for (const f of fixtures()) {
      const settings = { colours: 4, padding: 1, fit: true, smooth: true };
      const result = compare(f.picture, f.truth, settings);
      for (const variant of result.variants) {
        expect(variant.pixels).toHaveLength(1024);
        const colours = new Set<string>();
        for (let i = 0; i < variant.pixels.length; i += 4) {
          if (variant.pixels[i + 3])
            colours.add(Array.from(variant.pixels.slice(i, i + 3)).join(","));
          else expect(Array.from(variant.pixels.slice(i, i + 4))).toEqual([0, 0, 0, 0]);
        }
        if (variant.palette.length) expect(colours.size).toBeLessThanOrEqual(4);
      }
    }
  });
});
