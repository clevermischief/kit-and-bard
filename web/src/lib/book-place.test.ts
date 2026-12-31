import { describe, expect, it } from "vitest";
import { placeText } from "./book-place";

describe("placeText", () => {
  it("names the chapter, the time into it and the time into the whole title", () => {
    expect(
      placeText({
        at: 1,
        part: 3,
        part_title: "Chapter 2",
        part_position_ms: 50_000,
        part_length_ms: 600_000,
        position_ms: 1_250_000,
        length_ms: 36_000_000,
      }),
    ).toBe("Chapter 2, 0:50 in · 20:50 of 10:00:00 overall");
  });

  it("leaves out what the service did not say", () => {
    expect(placeText({ at: 1, part: 4 })).toBe("Chapter 4");
    expect(placeText({ at: 1, position_ms: 61_000 })).toBe("1:01 overall");
    expect(placeText({ at: 1 })).toBe("");
  });
});
