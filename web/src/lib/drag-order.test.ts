import { describe, expect, it } from "vitest";
import { clampDrag, dragShifts, dropIndex, moveSteps, type DragLayout } from "./drag-order";

// Five rows 56 px high with 6 px between them: tops 0, 62, 124, 186, 248.
const rows: DragLayout = { tops: [0, 62, 124, 186, 248], heights: [56, 56, 56, 56, 56] };

describe("dropIndex", () => {
  // The rows' middles are at 28, 90, 152, 214 and 276. The second row's edges are at 62 and 118.
  it("leaves a row where it is until its leading edge passes the next row's middle", () => {
    expect(dropIndex(rows, 1, 0)).toBe(1);
    expect(dropIndex(rows, 1, 34)).toBe(1); // bottom edge at 152, level with the third row's middle
    expect(dropIndex(rows, 1, 35)).toBe(2);
    expect(dropIndex(rows, 1, -34)).toBe(1); // top edge at 28, level with the first row's middle
    expect(dropIndex(rows, 1, -35)).toBe(0);
  });

  it("passes several rows in one drag", () => {
    // Example. The second row dragged 130 px down
    // has its bottom edge at 248: past the fourth row's middle, short of the fifth's, so it
    // lands fourth. Dragged 190 px, at 308, it is last.
    expect(dropIndex(rows, 1, 130)).toBe(3);
    expect(dropIndex(rows, 1, 190)).toBe(4);
    expect(dropIndex(rows, 1, 158)).toBe(3); // 276, level with the last row's middle
    expect(dropIndex(rows, 1, 159)).toBe(4);
    expect(dropIndex(rows, 4, -1000)).toBe(0);
    expect(dropIndex(rows, 0, 1000)).toBe(4);
  });

  it("measures a tall row by its own middle", () => {
    // The third row is open and 300 px high: its middle is at 274.
    const open: DragLayout = { tops: [0, 62, 124, 430], heights: [56, 56, 300, 56] };
    expect(dropIndex(open, 1, 150)).toBe(1); // bottom edge at 268
    expect(dropIndex(open, 1, 160)).toBe(2);
    expect(dropIndex(open, 3, -150)).toBe(3); // top edge at 280
    expect(dropIndex(open, 3, -160)).toBe(2);
  });

  it("reaches the first and the last place from where the list stops the row", () => {
    // A row cannot be dragged past the ends of the list, so its own middle never passes the
    // end row's middle. It must still be able to take the end place.
    const held = (layout: DragLayout, from: number, dy: number) =>
      dropIndex(layout, from, clampDrag(layout, from, dy));
    expect(held(rows, 4, -1000)).toBe(0);
    expect(held(rows, 0, 1000)).toBe(4);
    expect(held(rows, 1, -1000)).toBe(0);
    expect(held(rows, 3, 1000)).toBe(4);
    const open: DragLayout = { tops: [0, 62, 124, 430], heights: [56, 56, 300, 56] };
    expect(held(open, 2, -1000)).toBe(0); // the tall row to the top
    expect(held(open, 2, 1000)).toBe(3); // and to the bottom
    expect(held(open, 0, 1000)).toBe(3); // a short row past the tall one to the bottom
    expect(held(open, 3, -1000)).toBe(0);
  });
});

describe("clampDrag", () => {
  it("keeps the dragged row inside the list", () => {
    expect(clampDrag(rows, 1, -500)).toBe(-62);
    expect(clampDrag(rows, 1, 500)).toBe(186);
    expect(clampDrag(rows, 1, 40)).toBe(40);
    expect(clampDrag(rows, 0, -1)).toBe(0);
    expect(clampDrag(rows, 4, 1)).toBe(0);
  });
});

describe("dragShifts", () => {
  it("slides the rows that were passed, by the dragged row's height and the gap", () => {
    expect(dragShifts(rows, 1, 3, 130, 6)).toEqual([0, 130, -62, -62, 0]);
    expect(dragShifts(rows, 3, 0, -190, 6)).toEqual([62, 62, 62, -190, 0]);
    expect(dragShifts(rows, 2, 2, 12, 6)).toEqual([0, 0, 12, 0, 0]);
  });

  it("slides a tall row by the height of the short row that passed it", () => {
    // The third row is open and 300 px high. The second row, 56 px, is dragged below it:
    // the tall row moves up by 56 + 6, the room the short row left, not by its own height.
    const open: DragLayout = { tops: [0, 62, 124, 430], heights: [56, 56, 300, 56] };
    expect(dropIndex(open, 1, 200)).toBe(2);
    expect(dragShifts(open, 1, 2, 200, 6)).toEqual([0, 200, -62, 0]);
    // And the tall row dragged above the second makes that one step down by 300 + 6.
    expect(dragShifts(open, 2, 1, -100, 6)).toEqual([0, 306, -100, 0]);
  });
});

describe("moveSteps", () => {
  it("names each move of one place, in order", () => {
    expect(moveSteps(1, 3)).toEqual([
      { index: 1, by: 1 },
      { index: 2, by: 1 },
    ]);
    expect(moveSteps(3, 1)).toEqual([
      { index: 3, by: -1 },
      { index: 2, by: -1 },
    ]);
    expect(moveSteps(2, 2)).toEqual([]);
  });

  it("gives the order a drop should give when its steps are applied", () => {
    const after = (from: number, to: number): string[] => {
      const list = ["a", "b", "c", "d", "e"];
      for (const { index, by } of moveSteps(from, to)) {
        const a = list[index] ?? "",
          b = list[index + by] ?? "";
        list[index] = b;
        list[index + by] = a;
      }
      return list;
    };
    expect(after(1, 3)).toEqual(["a", "c", "d", "b", "e"]); // a drop of 130 px
    expect(after(1, 4)).toEqual(["a", "c", "d", "e", "b"]); // and of 190 px
    expect(after(3, 0)).toEqual(["d", "a", "b", "c", "e"]);
    expect(after(2, 2)).toEqual(["a", "b", "c", "d", "e"]);
  });
});
