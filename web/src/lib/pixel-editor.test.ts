import { describe, expect, it } from "vitest";
import { getPixel } from "./pixel-doc";
import { PixelEditor } from "./pixel-editor";

function editor() {
  let changes = 0;
  const e = new PixelEditor(() => {
    changes++;
  });
  return { e, changes: () => changes };
}
const at = (e: PixelEditor, x: number, y: number) => getPixel(e.pixels(), e.doc.side, x, y);

describe("pixel editor", () => {
  it("draws a gapless stroke as one undo step", () => {
    const { e, changes } = editor();
    e.setColour("#ff0000");
    e.press([0, 0]);
    e.drag([3, 0]);
    e.release();
    expect(at(e, 2, 0)).toEqual([255, 0, 0, 255]);
    expect(e.dirty).toBe(true);
    expect(changes()).toBeGreaterThan(0);
    e.undo();
    expect(at(e, 0, 0)).toEqual([0, 0, 0, 0]);
    expect(at(e, 3, 0)).toEqual([0, 0, 0, 0]);
    expect(e.canRedo).toBe(true);
  });

  it("fills on a press and picks a colour with the eyedropper, then goes back to the pencil", () => {
    const { e } = editor();
    e.setColour("#00ff00");
    e.setTool("fill");
    e.press([5, 5]);
    expect(at(e, 15, 15)).toEqual([0, 255, 0, 255]);
    expect(e.canUndo).toBe(true);
    e.setColour("#000000");
    e.setTool("eyedropper");
    e.press([1, 1]);
    expect(e.hex).toBe("#00ff00");
    expect(e.tool).toBe("pencil");
  });

  it("leaves no step for a stroke that changed nothing and ignores a bad colour", () => {
    const { e } = editor();
    e.setTool("eraser");
    e.press([0, 0]);
    e.release();
    expect(e.canUndo).toBe(false);
    expect(e.dirty).toBe(false);
    e.setColour("blue");
    expect(e.hex).toBe("#ffffff");
    expect(e.tool).toBe("eraser");
  });

  it("starts again from pixels or blank, forgetting undo", () => {
    const { e } = editor();
    e.press([0, 0]);
    e.release();
    const px = new Uint8ClampedArray(16 * 16 * 4).fill(255);
    e.replace(px);
    expect(e.canUndo).toBe(false);
    expect(e.dirty).toBe(false);
    expect(e.blank).toBe(false);
    e.replace();
    expect(e.blank).toBe(true);
  });
});
