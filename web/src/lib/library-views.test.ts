import { describe, expect, it } from "vitest";
import type { AnnotationSummary, LibraryCard, ListenerCard } from "./api/types.gen";
import { isFavourite, showCards } from "./library-views";

const card = (id: string): LibraryCard => ({ id, title: id, kind: "myo" }) as LibraryCard;
const cards = ["a", "b", "c", "d"].map(card);
const summaries = new Map<string, AnnotationSummary>([
  ["a", { card_id: "a", pinned: true, has_notes: false, visibility: "library", revision: 1 }],
  ["d", { card_id: "d", pinned: false, has_notes: false, visibility: "archived", revision: 1 }],
]);
const listeners = new Map<string, ListenerCard>([
  ["b", { card_id: "b", listeners: [1], stars: 5, revision: 1 }],
  ["c", { card_id: "c", listeners: [], stars: 3, revision: 1 }],
  ["d", { card_id: "d", listeners: [1], stars: 5, revision: 1 }],
]);
const ids = (list: LibraryCard[]) => list.map((item) => item.id);

describe("library views", () => {
  it("keeps the location views", () => {
    expect(ids(showCards(cards, summaries, listeners, "library", 0))).toEqual(["a", "b", "c"]);
    expect(ids(showCards(cards, summaries, listeners, "archived", 0))).toEqual(["d"]);
    expect(ids(showCards(cards, summaries, listeners, "all", 0))).toEqual(["a", "b", "c", "d"]);
  });

  it("shows favourites in the library only", () => {
    expect(ids(showCards(cards, summaries, listeners, "pinned", 0))).toEqual(["a"]);
    expect(ids(showCards(cards, summaries, listeners, "favourites", 0))).toEqual(["a", "b"]);
    expect(ids(showCards(cards, summaries, listeners, "listener:1", 0))).toEqual(["b"]);
    expect(ids(showCards(cards, summaries, listeners, "listener:2", 0))).toEqual([]);
  });

  it("filters by minimum rating within the view", () => {
    expect(ids(showCards(cards, summaries, listeners, "library", 3))).toEqual(["b", "c"]);
    expect(ids(showCards(cards, summaries, listeners, "all", 5))).toEqual(["b", "d"]);
    expect(ids(showCards(cards, summaries, listeners, "favourites", 4))).toEqual(["b"]);
  });

  it("marks household and listener favourites", () => {
    expect(isFavourite(summaries.get("a"), undefined)).toBe(true);
    expect(isFavourite(undefined, listeners.get("b"))).toBe(true);
    expect(isFavourite(undefined, listeners.get("c"))).toBe(false);
  });
});
