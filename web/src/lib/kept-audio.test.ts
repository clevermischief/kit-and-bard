import { describe, expect, it } from "vitest";
import { decodeKeptPlan, madeTitle, originalAddress, sampleAddress } from "./kept-audio";

// A ten-second book with three chapter marks, as the server lays it out by them.
const plan = {
  name: "Our Book.m4b",
  seconds: 10,
  bytes: 90000,
  layout: "parts",
  tempo: 100,
  chapters: 3,
  pieces: [
    {
      id: "pc-a",
      number: 1,
      title: "Opening Credits",
      parts: [1],
      of_part: [],
      start: 0,
      seconds: 3,
      plays: 3,
      bytes: 72000,
    },
    {
      id: "pc-b",
      number: 2,
      title: "Chapter 1",
      parts: [2],
      of_part: [],
      start: 3,
      seconds: 4,
      plays: 4,
      bytes: 96000,
    },
    {
      id: "pc-c",
      number: 3,
      title: "Chapter 2",
      parts: [3],
      of_part: [1, 2],
      start: 7,
      seconds: 3,
      plays: 3,
      bytes: 72000,
    },
  ],
};

describe("reading how the server would cut a kept file", () => {
  it("reads the file's own chapters and each piece's title", () => {
    const got = decodeKeptPlan(plan);
    expect(got.chapters).toBe(3);
    expect(got.pieces.map((piece) => [piece.title, piece.parts, piece.of_part])).toEqual([
      ["Opening Credits", [1], []],
      ["Chapter 1", [2], []],
      ["Chapter 2", [3], [1, 2]],
    ]);
    expect(got.pieces[1]).toMatchObject({ id: "pc-b", start: 3, seconds: 4, plays: 4 });
  });

  it("refuses an answer that is not a plan", () => {
    const wrong: Record<string, unknown>[] = [
      { ...plan, chapters: -1 },
      { ...plan, chapters: "3" },
      { ...plan, tempo: 150 },
      { ...plan, layout: "sideways" },
      { ...plan, pieces: [{ ...plan.pieces[0], id: "../etc" }] },
      { ...plan, pieces: [{ ...plan.pieces[0], title: 7 }] },
      { ...plan, pieces: [{ ...plan.pieces[0], parts: ["one"] }] },
      { ...plan, pieces: [{ ...plan.pieces[0], of_part: [1, 2, 3] }] },
      { ...plan, pieces: [{ ...plan.pieces[0], plays: -3 }] },
    ];
    for (const value of wrong) expect(() => decodeKeptPlan(value)).toThrow();
  });

  it("gives the addresses a parent hears the file from", () => {
    // A sample starts on a whole second; the original plays its stretch to a tenth.
    expect(sampleAddress(7, 732.6, 125)).toBe("/api/v1/builder/kept/7/sample?at=732&tempo=125");
    expect(originalAddress(7, 732, 1464)).toBe("/api/v1/studio/media/7/file#t=732.0,1464.0");
    expect(originalAddress(7, 0, 0)).toBe("/api/v1/studio/media/7/file");
  });
});

describe("asking the server to make a kept file's chapters", () => {
  it("asks for one chapter of one track for each piece, under the parent's names", () => {
    // Speeded up, each piece plays for half a second less than it takes from the file.
    const read = decodeKeptPlan({
      ...plan,
      tempo: 112,
      pieces: plan.pieces.map((piece) => ({ ...piece, plays: piece.seconds - 0.5 })),
    });
    const title = madeTitle(read, 41, { layout: "parts", target: 0, loudnorm: true }, [
      "The start",
      "Gran's turn",
    ]);
    // It is a kept file's, not a connected service's, and says how it was changed.
    expect([title.service, title.item, title.layout, title.target, title.loudnorm]).toEqual([
      0,
      "",
      "parts",
      0,
      true,
    ]);
    expect(title.kept).toEqual({ media: 41, name: "Our Book.m4b", tempo: 112 });
    // A chapter is as long as it plays for, not as long as what it took from the file.
    expect(
      title.chapters.map((c) => [
        c.title,
        c.tracks.length,
        c.tracks[0]?.title,
        c.tracks[0]?.piece.id,
        c.tracks[0]?.piece.start,
        c.tracks[0]?.piece.seconds,
        c.tracks[0]?.piece.bytes,
      ]),
    ).toEqual([
      ["The start", 1, "The start", "pc-a", 0, 2.5, 72000],
      ["Gran's turn", 1, "Gran's turn", "pc-b", 3, 3.5, 96000],
      ["", 1, "", "pc-c", 7, 2.5, 72000],
    ]);
  });
});
