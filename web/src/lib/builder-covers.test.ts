import { describe, it, expect } from "vitest";
import { coverLabel, decodeCovers, rollCover, startingChoice } from "./builder-covers";

const tile = "/api/v1/artwork/" + "a".repeat(64) + "/tile1";

describe("ready-made covers", () => {
  it("decodes the list and names covers in words", () => {
    const list = decodeCovers({
      covers: [
        { name: "cat-keytar_mint", picture: "cat-keytar", colour: "mint", image: tile },
        { name: "star_green", picture: "star", colour: "green", image: "" },
      ],
    });
    expect(list.covers.map((c) => c.name)).toEqual(["cat-keytar_mint", "star_green"]);
    expect(coverLabel("cat-keytar_mint")).toBe("Cat with keytar, Mint");
    expect(coverLabel("star_green")).toBe("Star, Green");
  });

  it("refuses names that do not match their parts and images from elsewhere", () => {
    for (const cover of [
      { name: "star_red", picture: "star", colour: "green", image: "" },
      {
        name: "star_green",
        picture: "star",
        colour: "green",
        image: "https://cdn.yoto.io/myo-cover/star_green.gif",
      },
      { name: "../x_y", picture: "x", colour: "y", image: "" },
    ]) {
      expect(() => decodeCovers({ covers: [cover] })).toThrow();
    }
  });

  it("starts from the draft and rolls a cover within the choice", () => {
    expect(startingChoice("", false)).toEqual({ picture: "random", colour: "random" });
    expect(startingChoice("", true)).toEqual({ picture: "", colour: "random" });
    expect(startingChoice("star_mint", true)).toEqual({ picture: "star", colour: "mint" });
    const covers = ["star_mint", "star_red", "bee_mint", "bee_red"].map((name) => {
      const [picture = "", colour = ""] = name.split("_");
      return { name, picture, colour, image: "" };
    });
    const last = (n: number) => n - 1;
    expect(rollCover(covers, "random", "mint", last)).toBe("bee_mint");
    expect(rollCover(covers, "star", "random", last)).toBe("star_red");
    expect(rollCover(covers, "random", "random", () => 0)).toBe("star_mint");
    expect(rollCover(covers, "star", "mint", last)).toBe("star_mint");
    expect(rollCover(covers, "", "mint")).toBe("");
    expect(rollCover(covers, "rocket", "random")).toBe("");
    for (let round = 0; round < 50; round++)
      expect(rollCover(covers, "random", "red")).toMatch(/_red$/);
    expect(coverLabel("random_mint")).toBe("Any picture, Mint");
  });
});
