import { expect, it } from "vitest";
import type { Picture } from "../pixel-resample";
import { fitSubject } from "./fit";
import { learnPalette, quantize } from "./palette";

function frame(offset: number): Picture {
  const data = new Uint8ClampedArray(1024);
  for (let y = 5; y < 9; y++) {
    for (let x = offset; x < offset + 4; x++) data.set([220, 60, 10, 255], (y * 16 + x) * 4);
  }
  return { width: 16, height: 16, data };
}

it("retains motion and exact colours with one palette and fixed framing across composited frames", () => {
  const frames = [frame(1), frame(4), frame(7), frame(4)];
  const palette = learnPalette(frames, 4);
  expect(palette).toEqual([[220, 60, 10]]);
  const bounds = { x: 0, y: 0, width: 16, height: 16 };
  const results = frames.map((src) => fitSubject(quantize(src, palette), 0, bounds));
  results.forEach((pixels, i) => expect(pixels).toEqual(frames[i]?.data));
  expect(results[1]).toEqual(results[3]);
  expect(results[0]).not.toEqual(results[2]);
});
