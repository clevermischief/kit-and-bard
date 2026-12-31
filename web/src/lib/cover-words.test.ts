import { describe, expect, it } from "vitest";
import {
  inkOn,
  keepText,
  lookFor,
  markWords,
  newText,
  readMark,
  readText,
  wrap,
  type CoverMark,
} from "./cover-words";

const behind = { top: "#102040", bottom: "#f0f0e0" };
const square = { top: 0.184, bottom: 0.816 }; // a square in the middle of the card
const mark: CoverMark = {
  kind: "corner",
  at: "top-right",
  name: "Lantern Tales",
  number: "3",
  colour: "#102030",
  font: "round",
};

describe("words on a cover", () => {
  it("start in the gap beside the picture, in a colour that reads there", () => {
    const first = newText("The Lantern Boat", square, behind, []);
    expect(first.y).toBeCloseTo(0.092, 2);
    expect([first.x, first.colour, first.effect]).toEqual([0.5, "#ffffff", "shadow"]);
    expect(newText("More", square, behind, [first]).y).toBeGreaterThan(first.y + 0.06);
    const low = newText("Below", { top: 0, bottom: 0.632 }, behind, []); // the picture is at the top
    expect(low.y).toBeGreaterThan(0.7);
    expect([low.colour, low.effect]).toEqual(["#000000", "none"]);
  });

  it("stay on the card, at sizes that can be read, and settle in the middle", () => {
    const text = newText("a", square, behind, []);
    expect(keepText({ ...text, x: 4, y: -1, size: 9 })).toMatchObject({ x: 1, y: 0, size: 0.5 });
    expect(keepText({ ...text, x: 0.51, size: 0 })).toMatchObject({ x: 0.5, size: 0.03 });
  });

  it("wrap at the card's width and keep the parent's own line breaks", () => {
    expect(wrap("The Lantern Boat\nby Wren", 12, (words) => words.length)).toEqual([
      "The Lantern",
      "Boat",
      "by Wren",
    ]);
    expect(wrap("Extraordinary", 5, (words) => words.length)).toEqual(["Extraordinary"]);
  });

  it("are read back only as this editor makes them", () => {
    const text = newText("Words", square, behind, []);
    expect(readText({ ...text })).toEqual(text);
    for (const bad of [
      { text: " " },
      { font: "wingdings" },
      { effect: "fire" },
      { colour: "red" },
      { size: NaN },
    ])
      expect(() => readText({ ...text, ...bad })).toThrow();
    expect(readMark({ ...mark })).toEqual(mark);
    expect(() => readMark({ ...mark, at: "middle" })).toThrow();
  });
});

describe("a series mark", () => {
  it("comes back by the series name, whatever its spacing or capitals", () => {
    const look = {
        name: "Lantern Tales",
        kind: "spine",
        at: "top-left",
        colour: "#405060",
        font: "story",
      },
      looks = [look];
    expect(lookFor("  lantern   TALES", looks)).toEqual({
      kind: "spine",
      at: "top-left",
      colour: "#405060",
      font: "story",
    });
    expect(lookFor("Lantern", looks)).toBeUndefined();
    expect(lookFor("", [{ ...look, name: "" }])).toBeUndefined();
  });

  it("says the series and the number, or whichever there is", () => {
    expect([
      markWords(mark),
      markWords({ ...mark, number: "" }),
      markWords({ ...mark, name: " " }),
    ]).toEqual(["Lantern Tales · 3", "Lantern Tales", "3"]);
  });

  it("writes in white or black, whichever reads better", () => {
    expect([inkOn("#102030"), inkOn("#ffe9a8"), inkOn("#000000"), inkOn("#ffffff")]).toEqual([
      "#ffffff",
      "#000000",
      "#ffffff",
      "#000000",
    ]);
  });
});
