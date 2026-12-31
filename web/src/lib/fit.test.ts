import { describe, expect, it } from "vitest";
import type { BuilderLimits } from "./api/types.gen";
import { firstChoice, fitLayout, fitTitles, needsFit, OWN } from "./fit";
import { plays, speedText, stem, tempoToFit } from "./fit";

// Yoto's limits as Studio plans with them: an hour and 100 MB a track, five hours a card.
const limits: BuilderLimits = {
  tracks: 100,
  track_seconds: 3600,
  card_seconds: 18000,
  upload_bytes: 100 << 20,
  card_bytes: 500 << 20,
  title_max: 100,
  label_max: 12,
  max_items: 500,
};
const MB = 1 << 20;

describe("making a file fit", () => {
  it("is needed for a file over 100 MB or over an hour, and not otherwise", () => {
    expect(needsFit(120 * MB, 1800, limits)).toBe(true); // half an hour of WAV
    expect(needsFit(80 * MB, 4000, limits)).toBe(true); // 66 min 40 s
    expect(needsFit(80 * MB, 3000, limits)).toBe(false);
    expect(needsFit(100 * MB, 3600, limits)).toBe(false); // exactly at both limits
    // An hour-long file is rarely an hour to the second.
    expect(needsFit(80 * MB, 3600.4, limits)).toBe(false);
    expect(needsFit(80 * MB, 3602, limits)).toBe(true);
  });

  it("leaves a file whose length the browser cannot read to go the usual way", () => {
    expect(needsFit(80 * MB, null, limits)).toBe(false);
    expect(needsFit(120 * MB, null, limits)).toBe(true);
  });

  it("finds the slowest speed at which a book fits a card", () => {
    // 5 h 30 min at 1.1 is exactly 5 hours; 5 h 15 min at 1.05 is exactly 5 hours.
    expect(tempoToFit(19800, 18000)).toBe(110);
    expect(tempoToFit(18900, 18000)).toBe(105);
    // 5 h 31 min is a minute too long at 1.1, so it takes 1.15.
    expect(tempoToFit(19860, 18000)).toBe(115);
    expect(tempoToFit(17000, 18000)).toBe(100);
    // 6 h 15 min at 1.25 is exactly 5 hours; a minute more fits at no speed offered.
    expect(tempoToFit(22500, 18000)).toBe(125);
    expect(tempoToFit(22560, 18000)).toBe(0);
    expect(tempoToFit(600, 0)).toBe(0);
  });

  it("counts listening time at a speed", () => {
    expect(plays(4000, 125)).toBe(3200);
    expect(plays(3600, 100)).toBe(3600);
    expect(plays(3600, 0)).toBe(3600); // no speed given is as recorded
    expect(speedText(125)).toBe("1.25");
    expect(speedText(110)).toBe("1.1");
    expect(speedText(100)).toBe("1");
  });

  it("names the chapters after the file", () => {
    const part = (name: string, n: number) => `${name}, part ${n}`;
    expect(stem("Our Book.m4b")).toBe("Our Book");
    expect(stem(".hidden")).toBe(".hidden");
    expect(stem("No ending")).toBe("No ending");
    expect(fitTitles("Our Book.m4b", 1, 100, part)).toEqual(["Our Book"]);
    expect(fitTitles("Our Book.m4b", 3, 100, part)).toEqual([
      "Our Book, part 1",
      "Our Book, part 2",
      "Our Book, part 3",
    ]);
    // The name gives way, never the part's number: ", part 12" is nine characters, so
    // seventeen leave eight for the name.
    expect(fitTitles("The Long Winter Tale.mp3", 12, 17, part)[11]).toBe("The Long, part 12");
    expect(fitTitles("The Long Winter Tale.mp3", 2, 17, part)).toEqual([
      "The Long, part 1",
      "The Long, part 2",
    ]);
    expect(fitTitles("The Long Winter Tale.mp3", 1, 8, part)).toEqual(["The Long"]);
  });

  it("asks for the file's own chapters, the fewest that fit, or a length", () => {
    expect(fitLayout(OWN)).toEqual({ layout: "parts", target: 0 });
    expect(fitLayout(0)).toEqual({ layout: "whole", target: 0 });
    // Twenty minutes of listening is 1,200 seconds.
    expect(fitLayout(20)).toEqual({ layout: "chunks", target: 1200 });
  });

  it("opens a book that marks its chapters on those chapters", () => {
    expect(firstChoice(12)).toBe(OWN);
    expect(firstChoice(0)).toBe(0); // a file with no marks: as long as fits
  });
});
