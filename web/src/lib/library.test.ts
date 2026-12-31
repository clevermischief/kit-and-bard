import { describe, it, expect } from "vitest";
import type { LibraryCard } from "./api/types.gen";
import { decodeLibrary, libraryCards, type OrderedSort } from "./library";
import { shuffled } from "./shuffle";

function card(title: string, value: number | null): LibraryCard {
  return {
    id: title,
    title,
    author: "",
    series: "",
    description: "",
    cover_url: "",
    kind: "official",
    duration: value,
    added_at: value,
    changed_at: value,
    played_at: value,
  };
}

describe("library dates and sorting", () => {
  it("keeps an old card in Added order when a later edit or play puts it first in another sort", () => {
    const cards = [
      { ...card("Old", 1), changed_at: 4, played_at: 2 },
      { ...card("Middle", 2), changed_at: 1, played_at: 4 },
      { ...card("New", 3), changed_at: 3, played_at: 1 },
    ];
    const newest = (key: OrderedSort) =>
      libraryCards(cards, "", "all", key, false).map((c) => c.title);
    expect(newest("added_at")).toEqual(["New", "Middle", "Old"]);
    expect(newest("changed_at")).toEqual(["Old", "New", "Middle"]);
    expect(newest("played_at")).toEqual(["Middle", "Old", "New"]);
  });
  it("shuffles the filtered cards by seed and keeps the order for the same seed", () => {
    const cards = Array.from({ length: 30 }, (_, index) => card(`Card ${index}`, index));
    const order = (seed: number) =>
      shuffled(libraryCards(cards, "", "all", "title", true), seed).map((c) => c.id);
    expect(order(99)).toEqual(order(99));
    expect(order(100)).not.toEqual(order(99));
    expect([...order(99)].sort()).toEqual(cards.map((c) => c.id).sort());
  });
  it("keeps unknown values last and reverses their alphabetical order for every numeric sort", () => {
    const cards = [
      card("Zebra", null),
      card("Bear", 20),
      card("Ant", null),
      card("Cat", 10),
      card("Dog", 0),
    ];
    for (const key of ["added_at", "changed_at", "played_at", "duration"] as OrderedSort[]) {
      expect(libraryCards(cards, "", "all", key, true).map((c) => c.title)).toEqual([
        "Dog",
        "Cat",
        "Bear",
        "Ant",
        "Zebra",
      ]);
      expect(libraryCards(cards, "", "all", key, false).map((c) => c.title)).toEqual([
        "Bear",
        "Cat",
        "Dog",
        "Zebra",
        "Ant",
      ]);
    }
    expect(cards.map((c) => c.title)).toEqual(["Zebra", "Bear", "Ant", "Cat", "Dog"]);
  });
  it("reverses title ties and handles entirely unknown collections", () => {
    for (const key of ["added_at", "changed_at", "played_at", "duration"] as OrderedSort[]) {
      expect(
        libraryCards([card("Ant", null), card("Zebra", null)], "", "all", key, false).map(
          (c) => c.title,
        ),
      ).toEqual(["Zebra", "Ant"]);
      expect(
        libraryCards([card("Ant", 10), card("Zebra", 10)], "", "all", key, false).map(
          (c) => c.title,
        ),
      ).toEqual(["Zebra", "Ant"]);
    }
  });
  it("searches accent-insensitively with small typos and filters types", () => {
    const cards = [
      { ...card("Forest", null), author: "René", series: "Woodland Tales" },
      { ...card("Journey", 10), kind: "myo" },
    ];
    expect(libraryCards(cards, "rene forst", "all", "title", true).map((c) => c.title)).toEqual([
      "Forest",
    ]);
    expect(libraryCards(cards, "foerst", "all", "title", true).map((c) => c.title)).toEqual([
      "Forest",
    ]);
    expect(libraryCards(cards, "woodland", "myo", "title", true)).toEqual([]);
    expect(libraryCards(cards, "", "myo", "title", false).map((c) => c.title)).toEqual(["Journey"]);
  });
  it("rejects unsafe artwork, malformed dates, duplicate IDs and private data without ready status", () => {
    const base = card("Forest", null);
    for (const patch of [
      { cover_url: "https://evil.test/art" },
      { cover_url: "https://card-content.yotoplay.com/art?secret=x" },
      { cover_url: "/api/v1/artwork/" + "a".repeat(64) + "/tile0" },
      { cover_url: "/api/v1/artwork/" + "a".repeat(64) + "/tile1/x" },
      { added_at: "today" },
      { played_at: -1 },
      { changed_at: Infinity },
      { title: "" },
      { kind: "wrong" },
    ]) {
      expect(() =>
        decodeLibrary({ status: "ready", synced_at: 1, cards: [{ ...base, ...patch }] }),
      ).toThrow();
    }
    expect(() => decodeLibrary({ status: "ready", synced_at: 1, cards: [base, base] })).toThrow();
    expect(() => decodeLibrary({ status: "not_linked", synced_at: 0, cards: [base] })).toThrow();
    expect(
      decodeLibrary({ status: "ready", synced_at: 1, cards: [base] }).cards[0]?.added_at,
    ).toBeNull();
    for (const cover of [
      "https://card-content.yotoplay.com/art?width=400",
      "https://cdn.yoto.io/art?width=800",
      "/api/v1/artwork/" + "a".repeat(64),
      "/api/v1/artwork/" + "a".repeat(64) + "/tile1",
    ]) {
      expect(
        decodeLibrary({ status: "ready", synced_at: 1, cards: [{ ...base, cover_url: cover }] })
          .cards[0]?.cover_url,
      ).toBe(cover);
    }
  });
});
