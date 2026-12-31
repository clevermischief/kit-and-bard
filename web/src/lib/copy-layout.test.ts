import { describe, expect, it } from "vitest";
import type { BuilderCopyPlanPiece, BuilderLimits } from "./api/types.gen";
import { copiedItems, progress, type CopiedTitle, type CopyRow } from "./builder-copies.svelte";
import { BITRATE, bookTitles, layOut, summarize } from "./copy-layout";

const limits = {
  tracks: 100,
  track_seconds: 3600,
  card_seconds: 5 * 3600,
  upload_bytes: 100 << 20,
  card_bytes: 500 << 20,
  title_max: 140,
  label_max: 9,
  max_items: 500,
} as BuilderLimits;

function piece(number: number, change: Partial<BuilderCopyPlanPiece> = {}): BuilderCopyPlanPiece {
  return {
    id: `pc-${number}`,
    number,
    title: `Chapter ${number}`,
    parts: [number],
    of_part: [],
    start: 0,
    seconds: 1800,
    bytes: 0,
    ...change,
  };
}

// The contract's chunks example: chapter 2 of an hour cut in three.
const cutBook = [
  piece(1, { title: "Chapter 1", parts: [1, 2], seconds: 1811.6 }),
  piece(2, { title: "Chapter 2", parts: [3], of_part: [1, 3], seconds: 1187.2 }),
  piece(3, { title: "Chapter 2", parts: [3], of_part: [2, 3], seconds: 1214.9 }),
  piece(4, { title: "Chapter 2", parts: [3], of_part: [3, 3], seconds: 1197.9 }),
];

describe("laying a copied title onto the card", () => {
  it("puts a chapter cut in several into one card chapter of tracks", () => {
    const chapters = layOut(cutBook, "parts", "The Lantern Boat", limits);
    expect(chapters.map((c) => [c.title, c.tracks.map((t) => t.title)])).toEqual([
      ["Chapter 1", ["Chapter 1"]],
      ["Chapter 2", ["Chapter 2 (1 of 3)", "Chapter 2 (2 of 3)", "Chapter 2 (3 of 3)"]],
    ]);
  });

  it("titles chunks by the chapters they hold", () => {
    const chapters = layOut(cutBook, "chunks", "The Lantern Boat", limits);
    expect(chapters.map((c) => c.title)).toEqual([
      "Chapters 1 to 2",
      "Chapter 2 (1 of 3)",
      "Chapter 2 (2 of 3)",
      "Chapter 2 (3 of 3)",
    ]);
    expect(chapters.every((c) => c.tracks.length === 1)).toBe(true);
    expect(layOut([piece(7, { title: " ", parts: [] })], "chunks", "Book", limits)[0]?.title).toBe(
      "Part 7",
    );
  });

  it("plays the whole book as one chapter a card, starting another when a card is full", () => {
    const long = Array.from({ length: 12 }, (_, i) => piece(i + 1, { seconds: 3600 }));
    const chapters = layOut(long, "whole", "Long Book", limits);
    expect(chapters.map((c) => [c.title, c.tracks.length])).toEqual([
      ["Long Book", 5],
      ["Long Book", 5],
      ["Long Book", 2],
    ]);
    expect(summarize(chapters, limits)).toEqual({
      bytes: 12 * 3600 * BITRATE,
      seconds: 12 * 3600,
      tracks: 12,
      cards: 3,
    });
  });

  it("counts cards as the several-cards split does: a chapter is never split", () => {
    const chapters = layOut(
      [
        piece(1, { seconds: 3 * 3600 }),
        piece(2, { seconds: 3 * 3600 }),
        piece(3, { seconds: 600, bytes: 1000 }),
      ],
      "parts",
      "Book",
      limits,
    );
    expect(summarize(chapters, limits).cards).toBe(2);
    expect(summarize([], limits)).toEqual({ bytes: 0, seconds: 0, tracks: 0, cards: 0 });
  });

  it("cuts titles to the card's limit", () => {
    const [chapter] = layOut([piece(1, { title: "x".repeat(300) })], "parts", "Book", limits);
    expect([...(chapter?.title ?? "")].length).toBe(140);
  });
});

describe("the draft's copied chapters", () => {
  const title: CopiedTitle = {
    service: 1,
    item: "item-17",
    layout: "parts",
    target: 0,
    loudnorm: true,
    chapters: layOut(cutBook, "parts", "Book", limits),
  };

  it("holds a one-piece chapter itself and a cut one as tracks, each with its place holder", () => {
    const items = copiedItems(title, "job1");
    expect(items[0]).toEqual({
      title: "Chapter 1",
      loudnorm: true,
      copy: {
        job: "job1",
        service: 1,
        item: "item-17",
        piece: "pc-1",
        layout: "parts",
        seconds: 1811.6,
      },
    });
    expect(items[1]?.tracks?.map((t) => t.copy?.piece)).toEqual(["pc-2", "pc-3", "pc-4"]);
    const chunked = copiedItems(
      {
        ...title,
        layout: "chunks",
        target: 1200,
        chapters: layOut([piece(1, { bytes: 99 })], "chunks", "Book", limits),
      },
      "job2",
    );
    expect(chunked[0]?.copy).toMatchObject({ target: 1200, bytes: 99 });
  });

  it("counts what is copied, what is left and what failed", () => {
    const rows: CopyRow[] = copiedItems(title, "job1")
      .flatMap((item) => [item, ...(item.tracks ?? [])])
      .filter((i) => i.copy)
      .map((item, key) => ({ key, item, failure: "" }));
    expect(progress(rows)).toEqual({ done: 0, total: 4, failed: 0 });
    const [first, second] = rows;
    if (!first || !second) throw new Error("no rows");
    first.item.audio = {
      sha256: "a".repeat(64),
      format: "mp3",
      duration: 1811,
      file_size: 9,
      loudnorm: true,
    };
    second.failure = "copy_short";
    expect(progress(rows)).toEqual({ done: 1, total: 4, failed: 1 });
  });
});

// A parent's own book file with chapter marks: one card chapter for each piece,
// named as the marks name them. Written out as a parent would expect to read them.
describe("naming the chapters of a book that marks its own", () => {
  it("uses each chapter's own title, and says which of how many for a long one", () => {
    expect(bookTitles(cutBook.slice(1), 140)).toEqual([
      "Chapter 2 (1 of 3)",
      "Chapter 2 (2 of 3)",
      "Chapter 2 (3 of 3)",
    ]);
    const marked = [
      piece(1, { title: "Opening Credits" }),
      piece(2, { title: "  The Storm  " }),
      piece(3, { title: "" }), // a mark with no title
    ];
    expect(bookTitles(marked, 140)).toEqual(["Opening Credits", "The Storm", "Part 3"]);
  });

  it("names a piece that holds several chapters by their numbers", () => {
    expect(bookTitles([piece(1, { title: "Opening Credits", parts: [1, 2, 3] })], 140)).toEqual([
      "Chapters 1 to 3",
    ]);
  });

  it("keeps a title within what a card allows", () => {
    expect(bookTitles([piece(1, { title: "The Storm and the Long Night" })], 9)).toEqual([
      "The Storm",
    ]);
  });
});
