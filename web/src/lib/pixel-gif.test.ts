import { describe, expect, it } from "vitest";
import { ICON_SIDE } from "./pixel-doc";
import { PixelEditor } from "./pixel-editor";
import { chosen, convertRequest, frameStart, shownDelay, tidyChoice } from "./pixel-gif";
import { gifDelays, gifFrames, type SourcePicture } from "./pixel-picture";

const ascii = (s: string) => [...s].map((c) => c.charCodeAt(0));

// gif builds a 2×2 GIF whose frames carry these delays in graphic control extensions.
function gif(delays: number[]): Uint8Array {
  const out = [...ascii("GIF89a"), 2, 0, 2, 0, 0x80, 0, 0, 0, 0, 0, 255, 255, 255];
  for (const d of delays) {
    out.push(0x21, 0xf9, 4, 0, d & 0xff, d >> 8, 0, 0);
    out.push(0x2c, 0, 0, 0, 0, 2, 0, 2, 0, 0, 2, 2, 0x44, 0x01, 0);
  }
  out.push(0x3b);
  return new Uint8Array(out);
}

describe("moving icons", () => {
  it("reads each frame's delay from the headers", () => {
    expect(gifDelays(gif([5, 0, 300]))).toEqual([5, 0, 300]);
    expect(gifFrames(gif([5, 0, 300]))).toBe(3);
  });

  it("times frames as browsers show them", () => {
    const delays = [5, 0, 1, 20];
    expect(shownDelay(0)).toBe(10);
    expect(frameStart(delays, 1)).toBe(0);
    expect(frameStart(delays, 4)).toBe(50 + 100 + 100);
    expect(chosen(delays, { from: 1, to: 4, every: 1 })).toEqual({ frames: 4, durationMs: 450 });
    expect(chosen(delays, { from: 2, to: 4, every: 2 })).toEqual({ frames: 2, durationMs: 400 }); // the range keeps its time
  });

  it("keeps a choice within the GIF", () => {
    expect(tidyChoice(10, { from: 0, to: 99, every: 0 })).toEqual({ from: 1, to: 10, every: 1 });
    expect(tidyChoice(10, { from: 7, to: 3, every: 2.6 })).toEqual({ from: 7, to: 7, every: 3 });
    expect(tidyChoice(10, { from: Number.NaN, to: 5, every: 1 })).toEqual({
      from: 1,
      to: 5,
      every: 1,
    });
  });

  it("sends the window in the file's own pixels", () => {
    const src = {
      picture: { width: 100, height: 50, data: new Uint8ClampedArray(100 * 50 * 4) },
      scale: 4,
    } as unknown as SourcePicture;
    const c = { from: 2, to: 9, every: 3 };
    expect(convertRequest("R0lG", src, "box", { x: 10, y: 5, size: 40 }, c)).toEqual({
      data: "R0lG",
      fit: "box",
      x: 40,
      y: 20,
      size: 160,
      ...c,
    });
    expect(convertRequest("R0lG", src, "contain", { x: 10, y: 5, size: 40 }, c)).toMatchObject({
      fit: "contain",
      x: 0,
      y: 0,
      size: 0,
    });
  });

  it("does not draw on a moving icon, and leaves moving mode for a new drawing", () => {
    const editor = new PixelEditor(() => {});
    const first = new Uint8ClampedArray(ICON_SIDE * ICON_SIDE * 4);
    editor.showMoving({ gif: new Uint8Array([71, 73, 70]), frames: 3, durationMs: 300 }, first);
    expect(editor.moving?.frames).toBe(3);
    editor.press([1, 1]);
    editor.release();
    expect(editor.blank).toBe(true);
    editor.replace();
    expect(editor.moving).toBeUndefined();
  });
});
