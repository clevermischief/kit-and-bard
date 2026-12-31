import { describe, expect, it } from "vitest";
import { isOwnCover, rollCover, startingChoice, OWN } from "./builder-covers";
import { decodeKeptCover, isKeptCover, keptCoverImage } from "./cover-store";

describe("own covers", () => {
  it("tells an own cover from a ready-made name", () => {
    for (const own of ["https://card-content.yotoplay.com/1erM5mAbc", "kept:12"]) {
      expect(isOwnCover(own)).toBe(true);
      expect(startingChoice(own, true)).toEqual({ picture: OWN, colour: "random" });
    }
    for (const other of [
      "star_green",
      "https://evil.example/card-content.yotoplay.com/x",
      "kept:0",
      "kept:1/../2",
      "kept:",
    ])
      expect(isOwnCover(other)).toBe(false);
    expect(
      rollCover(
        [{ name: "star_green", picture: "star", colour: "green", image: "" }],
        OWN,
        "random",
      ),
    ).toBe("");
  });

  it("shows only a cover kept here from here", () => {
    expect(keptCoverImage("kept:12")).toBe("/api/v1/builder/covers/12/image");
    expect(keptCoverImage("star_green")).toBe("");
    expect(isKeptCover("https://card-content.yotoplay.com/x1")).toBe(false);
  });

  it("takes only a kept cover with a design the editor can open", () => {
    const design = {
      version: 1,
      background: { kind: "soft", colour: "#102030" },
      pictures: [
        {
          picture: "b".repeat(64),
          x: 0.5,
          y: 0.2,
          width: 1.4,
          turn: 12,
          flip: true,
          crop_x: 0.1,
          crop_y: 0,
          crop_width: 0.9,
          crop_height: 1,
          shape: "arch",
        },
      ],
      texts: [
        {
          text: "Title",
          x: 0.5,
          y: 0.1,
          size: 0.1,
          font: "round",
          colour: "#ffffff",
          effect: "shadow",
        },
      ],
      mark: {
        kind: "spine",
        at: "top-left",
        name: "Tales",
        number: "2",
        colour: "#102030",
        font: "story",
      },
    };
    const kept = { cover: "kept:3", image: "/api/v1/builder/covers/3/image", design };
    expect(decodeKeptCover(kept)).toEqual(kept);
    expect(() => decodeKeptCover({ ...kept, image: "https://elsewhere/x" })).toThrow();
    expect(() =>
      decodeKeptCover({
        ...kept,
        design: { ...design, texts: [{ ...design.texts[0], font: "x" }] },
      }),
    ).toThrow();
    expect(() => decodeKeptCover({ ...kept, design: { ...design, version: 9 } })).toThrow();
    expect(() =>
      decodeKeptCover({
        ...kept,
        design: { ...design, pictures: [{ ...design.pictures[0], picture: "b" }] },
      }),
    ).toThrow();
  });
});
