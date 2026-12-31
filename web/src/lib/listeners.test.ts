import { describe, expect, it } from "vitest";
import type { ListenerOverview } from "./api/types.gen";
import {
  anyFavourite,
  cardIndex,
  decodeOverview,
  favourite,
  isFavouriteView,
  rated,
  withCard,
} from "./listeners";

const overview: ListenerOverview = {
  listeners: [
    { id: 1, name: "Ada", colour: "green", players: ["p1"], revision: 1 },
    { id: 2, name: "Bo", colour: "", players: [], revision: 3 },
  ],
  cards: [
    { card_id: "c1", listeners: [1], stars: 4, revision: 2 },
    { card_id: "c2", listeners: [], stars: 2, revision: 1 },
    { card_id: "c3", listeners: [2], stars: 0, revision: 1 },
  ],
  max_profiles: 12,
  max_favourites: 500,
};

describe("listeners", () => {
  it("decodes the overview and rejects bad rows", () => {
    expect(decodeOverview(structuredClone(overview))).toEqual(overview);
    const [first, second] = overview.listeners as [
      ListenerOverview["listeners"][number],
      ListenerOverview["listeners"][number],
    ];
    const [card, ...cards] = overview.cards as [
      ListenerOverview["cards"][number],
      ...ListenerOverview["cards"],
    ];
    expect(() =>
      decodeOverview({ ...overview, cards: [{ ...card, stars: 6 }, ...cards] }),
    ).toThrow();
    expect(() =>
      decodeOverview({ ...overview, listeners: [{ ...first, colour: "#ff8800" }, second] }),
    ).toThrow();
    expect(() =>
      decodeOverview({ ...overview, listeners: [{ ...first, name: "  " }, second] }),
    ).toThrow();
  });

  it("filters household, any and one listener's favourites", () => {
    const index = cardIndex(overview);
    expect(favourite("pinned", true, undefined)).toBe(true);
    expect(favourite("pinned", false, index.get("c1"))).toBe(false);
    expect(favourite("favourites", false, index.get("c1"))).toBe(true);
    expect(favourite("favourites", true, undefined)).toBe(true);
    expect(favourite("favourites", false, index.get("c2"))).toBe(false);
    expect(favourite("listener:2", false, index.get("c3"))).toBe(true);
    expect(favourite("listener:1", true, index.get("c3"))).toBe(false);
    expect(isFavouriteView("listener:7")).toBe(true);
    expect(isFavouriteView("listener:x")).toBe(false);
    expect(isFavouriteView("archived")).toBe(false);
  });

  it("filters by minimum stars", () => {
    const index = cardIndex(overview);
    expect(rated(index.get("c2"), 0)).toBe(true);
    expect(rated(index.get("c2"), 3)).toBe(false);
    expect(rated(index.get("c1"), 4)).toBe(true);
    expect(rated(undefined, 1)).toBe(false);
  });

  it("finds every listener's favourites", () => {
    expect(anyFavourite(null).size).toBe(0);
    expect([...anyFavourite(overview)].sort()).toEqual(["c1", "c3"]);
  });

  it("replaces a saved card", () => {
    const next = withCard(overview, { card_id: "c2", listeners: [1], stars: 5, revision: 2 });
    expect(next.cards).toHaveLength(3);
    expect(cardIndex(next).get("c2")?.stars).toBe(5);
  });
});
