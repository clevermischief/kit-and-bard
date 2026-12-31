import { describe, expect, it } from "vitest";
import { selectionRange, toggleSelection } from "./library-selection";
describe("card selection", () => {
  it("toggles without mutating prior choices and selects ranges in either direction", () => {
    const original = new Set(["A"]);
    expect([...toggleSelection(original, "B")]).toEqual(["A", "B"]);
    expect([...toggleSelection(original, "A")]).toEqual([]);
    expect([...original]).toEqual(["A"]);
    expect([...selectionRange(["A", "B", "C", "D"], "D", "B", new Set())]).toEqual(["B", "C", "D"]);
    expect([...selectionRange(["A", "B", "C", "D"], "B", "C", original)]).toEqual(["A", "B", "C"]);
    expect([...selectionRange(["A"], "missing", "A", original)]).toEqual(["A"]);
  });
  it("bounds large selections and allows deselection at the limit", () => {
    const ids = Array.from({ length: 600 }, (_, index) => String(index));
    const chosen = selectionRange(ids, "0", "599", new Set());
    expect(chosen.size).toBe(500);
    expect(toggleSelection(chosen, "599").size).toBe(500);
    expect(toggleSelection(chosen, "0").size).toBe(499);
  });
});
