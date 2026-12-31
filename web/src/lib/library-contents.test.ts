import { describe, expect, it } from "vitest";
import { contentMatches, decodeContents } from "./library-contents";
import { libraryCards, matchingLibraryCards } from "./library";
import type { ContentTitle, LibraryCard } from "./api/types.gen";
const cards: LibraryCard[] = [
  {
    id: "A",
    title: "Forest",
    author: "",
    series: "",
    description: "",
    cover_url: "",
    kind: "myo",
    duration: null,
    added_at: null,
    changed_at: null,
    played_at: null,
  },
];
const chapter: ContentTitle = { card_id: "A", chapter: 2, track: 0, title: "Moon caf?" };
const track: ContentTitle = { card_id: "A", chapter: 3, track: 2, title: "The hidden path" };
describe("cached chapter search", () => {
  it("matches titles, accents, typos and mixed card/content terms with exact descriptive ordinals", () => {
    for (const query of ["moon", "cafe", "mooon", "forest moon"])
      expect(contentMatches(cards, [chapter, track], query).get("A")).toEqual([chapter]);
    expect(contentMatches(cards, [chapter, track], "hidden").get("A")).toEqual([track]);
    const matches = contentMatches(cards, [chapter, track], "hidden");
    expect(
      libraryCards(
        matchingLibraryCards(cards, "hidden", new Set(matches.keys())),
        "",
        "all",
        "played_at",
        false,
      ),
    ).toEqual(cards);
    expect(
      libraryCards(
        matchingLibraryCards(cards, "hidden", new Set(matches.keys())),
        "",
        "official",
        "title",
        true,
      ),
    ).toEqual([]);
    expect(contentMatches(cards, [chapter, track], "moon hidden").size).toBe(0);
  });
  it("omits nonmember cards, empty queries and repeated single-track titles; caps snippets", () => {
    expect(
      contentMatches(
        cards,
        [chapter, { ...chapter, track: 1 }, { ...chapter, card_id: "B" }],
        "moon",
      ).get("A"),
    ).toEqual([chapter]);
    expect(contentMatches(cards, [chapter], "").size).toBe(0);
    expect(contentMatches(cards, [chapter], "forest").size).toBe(0);
    expect(
      contentMatches(
        cards,
        Array.from({ length: 10 }, (_, n) => ({ ...chapter, chapter: n + 1 })),
        "moon",
      ).get("A"),
    ).toHaveLength(3);
  });
  it("validates the local index boundary", () => {
    const base = { titles: [chapter], indexed_cards: 1, total_cards: 2, truncated: false };
    expect(decodeContents(base)).toEqual(base);
    for (const patch of [
      { chapter: 0 },
      { track: -1 },
      { chapter: 1.5 },
      { title: "" },
      { title: "x".repeat(513) },
      { card_id: "../secret" },
    ])
      expect(() => decodeContents({ ...base, titles: [{ ...chapter, ...patch }] })).toThrow();
    for (const patch of [
      { indexed_cards: 3 },
      { total_cards: -1 },
      { titles: null },
      { truncated: "no" },
    ])
      expect(() => decodeContents({ ...base, ...patch })).toThrow();
  });
});
