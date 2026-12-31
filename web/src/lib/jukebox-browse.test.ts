import { describe, expect, it } from "vitest";
import type { HeraldCard, HeraldPerson } from "./api/types.gen";
import {
  DEFAULT_SORT,
  jukeboxFavourites,
  jukeboxOrder,
  nextSort,
  pageLook,
  picksFor,
  picksGrid,
  popularQuery,
  SORT_BUTTONS,
  tileGrid,
} from "./jukebox-browse";
import { favouriteWeights, pickCards } from "./pick-rules";

const card = (id: string, added: number | null, extra: Partial<HeraldCard> = {}): HeraldCard => ({
  id,
  title: id,
  cover: "",
  series: "",
  added_at: added,
  played_at: null,
  favourite: false,
  stars: 0,
  people: [],
  ...extra,
});
const cards = [card("Bee", 2), card("Ant", 3), card("Cat", 1), card("Dog", null)];
const ids = (list: HeraldCard[]) => list.map((c) => c.id);

describe("DEFAULT_SORT", () => {
  it("opens on Last played", () => {
    expect(DEFAULT_SORT).toBe("recent");
  });
});

describe("jukeboxOrder", () => {
  it("sorts in the Library's order, unknown dates last", () => {
    expect(ids(jukeboxOrder(cards, "newest", 0))).toEqual(["Ant", "Bee", "Cat", "Dog"]);
    expect(ids(jukeboxOrder(cards, "oldest", 0))).toEqual(["Cat", "Bee", "Ant", "Dog"]);
    expect(ids(jukeboxOrder(cards, "az", 0))).toEqual(["Ant", "Bee", "Cat", "Dog"]);
    expect(ids(jukeboxOrder(cards, "za", 0))).toEqual(["Dog", "Cat", "Bee", "Ant"]);
  });

  it("puts the most listened first, then the rest newest first", () => {
    expect(
      ids(jukeboxOrder(cards, "popular", 0, { popular: ["Cat", "Gone", "Dog"], recent: [] })),
    ).toEqual(["Cat", "Dog", "Ant", "Bee"]);
    expect(ids(jukeboxOrder(cards, "popular", 0))).toEqual(["Ant", "Bee", "Cat", "Dog"]);
  });

  it("puts the recently played first, then the rest by the household's last play", () => {
    const played = [
      card("Bee", 2, { played_at: 5 }),
      card("Ant", 3),
      card("Cat", 1, { played_at: 9 }),
      card("Dog", null, { played_at: 1 }),
    ];
    expect(ids(jukeboxOrder(played, "recent", 0, { popular: [], recent: ["Dog"] }))).toEqual([
      "Dog",
      "Cat",
      "Bee",
      "Ant",
    ]);
    expect(ids(jukeboxOrder(played, "recent", 0))).toEqual(["Cat", "Bee", "Dog", "Ant"]);
  });

  it("shuffles in an order that holds for one seed", () => {
    const first = ids(jukeboxOrder(cards, "shuffle", 7));
    expect(ids(jukeboxOrder([...cards].reverse(), "shuffle", 7))).toEqual(first);
    expect([...first].sort()).toEqual(["Ant", "Bee", "Cat", "Dog"]);
  });
});

describe("sort buttons", () => {
  it("start on Most popular, pair Newest with Oldest and A to Z with Z to A, and end with Shuffle", () => {
    expect(SORT_BUTTONS.map((button) => [...button])).toEqual([
      ["popular"],
      ["newest", "oldest"],
      ["az", "za"],
      ["shuffle"],
    ]);
    expect(nextSort(["newest", "oldest"], "popular")).toBe("newest");
    expect(nextSort(["newest", "oldest"], "newest")).toBe("oldest");
    expect(nextSort(["newest", "oldest"], "oldest")).toBe("newest");
    expect(nextSort(["shuffle"], "shuffle")).toBe("shuffle");
  });
});

describe("whose listening", () => {
  const people: HeraldPerson[] = [
    { id: 1, name: "A", colour: "", players: ["p1"] },
    { id: 2, name: "B", colour: "", players: ["p1", "p2"] },
  ];
  it("follows the chosen child, else the chosen player, else the household", () => {
    expect(popularQuery({ person: 2, player: "p1" })).toBe("?person=2");
    expect(popularQuery({ person: null, player: "p 1" })).toBe("?player=p%201");
    expect(popularQuery({ person: null, player: "" })).toBe("");
    expect(picksFor({ person: 2, player: "p1" }, people)).toEqual([2]);
    expect(picksFor({ person: null, player: "p2" }, people)).toEqual([2]);
    expect(picksFor({ person: null, player: "" }, people)).toEqual([]);
  });

  it("weights a chosen person's favourites as the Library does", () => {
    const pool = [
      card("A", 1, { people: [1], stars: 3 }),
      card("B", 1, { favourite: true }),
      card("C", 1),
    ];
    const facts = jukeboxFavourites(pool);
    expect([...favouriteWeights(pool, facts, [1]).entries()]).toEqual([["A", 4]]);
    const picked = pickCards(
      {
        pool,
        weights: favouriteWeights(pool, facts, [1]),
        count: 2,
        favourites: 1,
        avoid: new Set(),
      },
      (values) => values.fill(0),
    );
    expect(picked.map((c) => c.id)).toContain("A");
  });
});

describe("layouts that fit without scrolling", () => {
  it("fits four to nine picks, keeping covers at least 110 px wide when it can", () => {
    const tablet = picksGrid(900, 560);
    expect(tablet.columns * tablet.rows).toBeGreaterThanOrEqual(4);
    expect(tablet.columns * tablet.rows).toBeLessThanOrEqual(9);
    const tiny = picksGrid(300, 200);
    expect(tiny.columns * tiny.rows).toBe(4);
  });

  it("counts how many chapter tiles fit", () => {
    expect(tileGrid(600, 400, 136, 132)).toEqual({ columns: 4, rows: 2 });
    expect(tileGrid(50, 50, 136, 132)).toEqual({ columns: 1, rows: 1 });
  });
});

describe("pageLook", () => {
  it("puts the address first, then the screen, then the parent's default", () => {
    expect(pageLook("dark", "light", "dim")).toBe("dark");
    expect(pageLook("", "light", "dim")).toBe("light");
    expect(pageLook("", "", "dim")).toBe("dim");
  });
});
