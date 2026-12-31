import { describe, expect, it } from "vitest";
import { chapterScroll, trackClock } from "./jukebox-remote";

describe("jukebox remote", () => {
  it("writes times as m:ss and h:mm:ss", () => {
    expect(trackClock(0)).toBe("0:00");
    expect(trackClock(83.9)).toBe("1:23");
    expect(trackClock(3725)).toBe("1:02:05");
    expect(trackClock(-4)).toBe("0:00");
  });

  it("rests the chapter list with the playing chapter one row down", () => {
    const rows = [0, 44, 88, 132, 176, 220];
    expect(chapterScroll(rows, 0, 100)).toBe(0);
    expect(chapterScroll(rows, 1, 100)).toBe(0);
    expect(chapterScroll(rows, 2, 100)).toBe(44);
    expect(chapterScroll(rows, 5, 100)).toBe(100);
    expect(chapterScroll(rows, -1, 100)).toBe(0);
    expect(chapterScroll(rows, 9, 100)).toBe(0);
    expect(chapterScroll(rows, 2, 200, 0)).toBe(88);
  });
});
