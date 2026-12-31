import { describe, it, expect } from "vitest";
import type {
  AnnotationSummary,
  LibraryCard,
  ListenerCard,
  ListenerOverview,
} from "./api/types.gen";
import {
  activeCards,
  favouriteShare,
  favouriteWeights,
  linkedListeners,
  pickCards,
  pickCount,
  type PickSource,
} from "./card-picks";

function card(id: string, series = ""): LibraryCard {
  return {
    id,
    title: id,
    author: "",
    series,
    description: "",
    cover_url: "",
    kind: "official",
    duration: null,
    added_at: null,
    changed_at: null,
    played_at: null,
  };
}
function summary(id: string, extra: Partial<AnnotationSummary> = {}): AnnotationSummary {
  return {
    card_id: id,
    pinned: false,
    has_notes: false,
    visibility: "library",
    revision: 1,
    ...extra,
  };
}
function entry(id: string, listeners: number[], stars = 0): ListenerCard {
  return { card_id: id, listeners, stars, revision: 1 };
}
function overview(cards: ListenerCard[]): ListenerOverview {
  return {
    listeners: [
      { id: 1, name: "A", colour: "", players: ["p1"], revision: 1 },
      { id: 2, name: "B", colour: "", players: ["p1", "p2"], revision: 1 },
    ],
    cards,
    max_profiles: 12,
    max_favourites: 500,
  };
}
const cards = Array.from({ length: 60 }, (_, index) => card(`c${index}`));

describe("picks", () => {
  it("fits six on a phone, nine on a tall screen and four on a very small one", () => {
    expect(pickCount(390, 844)).toBe(6);
    expect(pickCount(430, 932)).toBe(6);
    expect(pickCount(320, 568)).toBe(4);
    expect(pickCount(1440, 900)).toBe(6);
    expect(pickCount(1440, 1300)).toBe(9);
    for (const [w, h] of [
      [200, 300],
      [5000, 5000],
      [800, 600],
    ] as const) {
      expect(pickCount(w, h)).toBeGreaterThanOrEqual(4);
      expect(pickCount(w, h)).toBeLessThanOrEqual(9);
    }
  });

  it("mixes in two or three favourites, fewer for anyone", () => {
    expect([4, 6, 9].map((count) => favouriteShare(count, true))).toEqual([2, 2, 3]);
    expect([4, 6, 9].map((count) => favouriteShare(count, false))).toEqual([1, 1, 2]);
  });

  it("leaves archived cards out and finds a player's listeners", () => {
    const source: PickSource = {
      cards: [card("a"), card("b")],
      summaries: new Map([["b", summary("b", { visibility: "archived" })]]),
      listeners: null,
    };
    expect(activeCards(source).map((c) => c.id)).toEqual(["a"]);
    expect(linkedListeners(overview([]).listeners, "p2")).toEqual([2]);
    expect(linkedListeners(overview([]).listeners, "p1")).toEqual([1, 2]);
  });

  it("weights favourites by stars, for the chosen listeners or for the household", () => {
    const source: PickSource = {
      cards,
      summaries: new Map([["c5", summary("c5", { pinned: true })]]),
      listeners: overview([entry("c1", [1], 4), entry("c2", [2]), entry("c3", [], 5)]),
    };
    expect([...favouriteWeights(cards, source, [1])]).toEqual([["c1", 5]]);
    expect([...favouriteWeights(cards, source, [1, 2])]).toEqual([
      ["c1", 5],
      ["c2", 1],
    ]);
    expect([...favouriteWeights(cards, source, [])].sort()).toEqual([
      ["c1", 5],
      ["c2", 1],
      ["c5", 1],
    ]);
  });

  it("returns the count asked for, each card once, with the favourites in it", () => {
    const weights = new Map([
      ["c7", 1],
      ["c8", 1],
      ["c9", 1],
    ]);
    for (let round = 0; round < 50; round++) {
      const picks = pickCards({ pool: cards, weights, count: 6, favourites: 2, avoid: new Set() });
      expect(picks).toHaveLength(6);
      expect(new Set(picks.map((c) => c.id)).size).toBe(6);
      expect(picks.filter((c) => weights.has(c.id)).length).toBeGreaterThanOrEqual(2);
    }
  });

  it("prefers higher-rated favourites", () => {
    const weights = new Map([
      ["c1", 6],
      ["c2", 1],
    ]);
    let high = 0;
    for (let round = 0; round < 400; round++)
      if (
        pickCards({ pool: cards, weights, count: 4, favourites: 1, avoid: new Set() }).some(
          (c) => c.id === "c1",
        )
      )
        high++;
    expect(high).toBeGreaterThan(300);
  });

  it("stays away from recent sets while there are other cards, and reuses them when there are not", () => {
    const avoid = new Set(cards.slice(0, 54).map((c) => c.id));
    const picks = pickCards({ pool: cards, weights: new Map(), count: 6, favourites: 0, avoid });
    expect(picks.map((c) => c.id).sort()).toEqual(
      cards
        .slice(54)
        .map((c) => c.id)
        .sort(),
    );
    const small = cards.slice(0, 5);
    expect(
      pickCards({
        pool: small,
        weights: new Map(),
        count: 6,
        favourites: 0,
        avoid: new Set(small.map((c) => c.id)),
      }),
    ).toHaveLength(5);
  });

  it("keeps the favourites in a new set even when they were just shown", () => {
    const weights = new Map([
      ["c1", 1],
      ["c2", 1],
    ]);
    const picks = pickCards({
      pool: cards,
      weights,
      count: 6,
      favourites: 2,
      avoid: new Set(["c1", "c2", "c3"]),
    });
    expect(picks.map((c) => c.id)).toEqual(expect.arrayContaining(["c1", "c2"]));
    expect(picks.map((c) => c.id)).not.toContain("c3");
  });

  it("avoids two cards from one series while it can", () => {
    const pool = [
      ...Array.from({ length: 10 }, (_, index) => card(`s${index}`, "Saga")),
      card("x1"),
      card("x2"),
      card("x3"),
    ];
    for (let round = 0; round < 30; round++) {
      expect(
        pickCards({ pool, weights: new Map(), count: 4, favourites: 0, avoid: new Set() }).filter(
          (c) => c.series === "Saga",
        ),
      ).toHaveLength(1);
    }
  });
});
