import { describe, expect, it } from "vitest";
import {
  hexToHsv,
  hsvToHex,
  hsvToRgb,
  pointerAt,
  readHex,
  rgbToHsv,
  stepHsv,
} from "./pixel-colour";
import { PALETTE } from "./pixel-palette";

describe("pixel colour picker maths", () => {
  it("turns hue, saturation and brightness into colours", () => {
    expect(hsvToRgb({ h: 0, s: 1, v: 1 })).toEqual([255, 0, 0]);
    expect(hsvToRgb({ h: 120, s: 1, v: 1 })).toEqual([0, 255, 0]);
    expect(hsvToRgb({ h: 240, s: 1, v: 0.5 })).toEqual([0, 0, 128]);
    expect(hsvToHex({ h: 200, s: 0, v: 1 })).toBe("#ffffff");
    expect(hsvToHex({ h: 200, s: 1, v: 0 })).toBe("#000000");
  });

  it("round-trips every palette colour exactly", () => {
    for (const hex of PALETTE) expect(hsvToHex(hexToHsv(hex) ?? { h: 0, s: 0, v: 0 })).toBe(hex);
  });

  it("keeps the hue for greys, so the square does not jump back to red", () => {
    expect(rgbToHsv(128, 128, 128, 210)).toEqual({ h: 210, s: 0, v: 128 / 255 });
    expect(hexToHsv("#000000", 90)?.h).toBe(90);
    expect(hexToHsv("#ff0000", 90)?.h).toBe(0);
  });

  it("drops alpha and refuses anything that is not a colour", () => {
    expect(hexToHsv("#ff000080")).toEqual({ h: 0, s: 1, v: 1 });
    expect(hexToHsv("red")).toBeUndefined();
  });

  it("reads the hex field forgivingly", () => {
    expect(readHex("#3A7BD5")).toBe("#3a7bd5");
    expect(readHex(" 3a7bd5 ")).toBe("#3a7bd5");
    expect(readHex("#abc")).toBe("#aabbcc");
    expect(readHex("abcd")).toBeUndefined();
    expect(readHex("#3a7bd5ff")).toBeUndefined();
    expect(readHex("")).toBeUndefined();
  });

  it("steps with the keyboard, larger with Shift, within bounds", () => {
    const c = { h: 355, s: 0.5, v: 0.995 };
    expect(stepHsv(c, "ArrowRight", false, "plane")?.s).toBeCloseTo(0.51);
    expect(stepHsv(c, "ArrowLeft", true, "plane")?.s).toBeCloseTo(0.4);
    expect(stepHsv(c, "ArrowUp", true, "plane")?.v).toBe(1);
    expect(stepHsv(c, "ArrowRight", true, "hue")?.h).toBe(359);
    expect(stepHsv(c, "Home", false, "hue")?.h).toBe(0);
    expect(stepHsv(c, "Home", false, "plane")).toBeUndefined();
    expect(stepHsv(c, "a", false, "hue")).toBeUndefined();
  });

  it("measures pointers as clamped fractions", () => {
    const box = { left: 10, top: 20, width: 100, height: 50 } as DOMRect;
    expect(pointerAt({ clientX: 60, clientY: 45 }, box)).toEqual([0.5, 0.5]);
    expect(pointerAt({ clientX: -5, clientY: 500 }, box)).toEqual([0, 1]);
  });
});
