import shelf from "../../../internal/library/testdata/shelf.json";
import { describe, expect, it } from "vitest";
import { cardSortKey, orderCards, parseCardSort, titleSortKey } from "./card-order";

describe("parseCardSort", () => {
  it("reads the shuffle's old name and refuses unknown sorts", () => {
    expect(parseCardSort("random")).toBe("shuffle");
    expect(parseCardSort("shuffle")).toBe("shuffle");
    expect(parseCardSort("added_at")).toBe("added_at");
    expect(parseCardSort("loudest")).toBeNull();
  });
});

describe("orderCards", () => {
  it("treats a field a card does not have as unknown", () => {
    const cards = [
      { id: "b", title: "B" },
      { id: "a", title: "A", duration: 5 },
    ];
    expect(orderCards(cards, "duration", true).map((c) => c.id)).toEqual(["a", "b"]);
    expect(orderCards(cards, "title", false).map((c) => c.id)).toEqual(["b", "a"]);
  });
});

describe("A to Z as a shelf files it", () => {
  const titles = (cards: { id: string; title: string; series?: string }[]) =>
    orderCards(cards, "title", true).map((card) => card.title);

  it("ignores a leading The, A or An, marks and dashes", () => {
    expect(titleSortKey("The Boxcar Children")).toBe("Boxcar Children");
    expect(titleSortKey("A Bear Called Paddington")).toBe("Bear Called Paddington");
    expect(titleSortKey("Barbie® Music Hits")).toBe("Barbie Music Hits");
    expect(titleSortKey("“Twas the Night")).toBe("Twas the Night");
    expect(titleSortKey("5-Minute Fairy Stories")).toBe("5 Minute Fairy Stories");
    expect(titleSortKey("The")).toBe("The");
    expect(
      titles([
        { id: "1", title: "The Boxcar Children" },
        { id: "2", title: "Bluey" },
        { id: "3", title: "Cars" },
      ]),
    ).toEqual(["Bluey", "The Boxcar Children", "Cars"]);
  });

  it("keeps a numbered series together in number order", () => {
    const cards = [
      { id: "1", title: "The Silver Chair (Chronicles of Narnia Book 6)" },
      { id: "2", title: "The Magician's Nephew (Chronicles of Narnia Book 1)" },
      { id: "3", title: "The Book of Arralan Season 10: Later" },
      { id: "4", title: "The Book of Arralan Season 2: The Prism" },
      { id: "5", title: "Nancy Drew Diaries #2: Strangers on a Train" },
      { id: "6", title: "Nancy Drew Diaries #1: Curse of the Arctic Star" },
    ];
    expect(titles(cards)).toEqual([
      "The Book of Arralan Season 2: The Prism",
      "The Book of Arralan Season 10: Later",
      "The Magician's Nephew (Chronicles of Narnia Book 1)",
      "The Silver Chair (Chronicles of Narnia Book 6)",
      "Nancy Drew Diaries #1: Curse of the Arctic Star",
      "Nancy Drew Diaries #2: Strangers on a Train",
    ]);
  });

  it("names a series from the card when the title starts with its number, and files sets by title", () => {
    expect(cardSortKey({ title: "Book 3: The End", series: "The Saga" })).toBe("Saga 3 End");
    expect(cardSortKey({ title: "Book 3: The End" })).toBe("Book 3 The End");
    expect(
      cardSortKey({ title: "BrainBots: Our Planet - Volcanoes", series: "BrainBots: Our Planet" }),
    ).toBe("BrainBots Our Planet Volcanoes");
    expect(cardSortKey({ title: "Notebook 3" })).toBe("Notebook 3");
  });
});

it("shares the server filing fixture, honours projected positions and uses one fallback for mixed responses", () => {
  expect(orderCards(shelf.cards, "title", true).map((c) => c.id)).toEqual(shelf.order);
  const scoped = [
    { id: "a", title: "Alpha", shelf_position: 2 },
    { id: "z", title: "Zoo", shelf_position: 1 },
  ];
  expect(orderCards(scoped, "title", true).map((c) => c.id)).toEqual(["z", "a"]);
  expect(
    orderCards([...scoped, { id: "b", title: "Book" }], "title", true).map((c) => c.id),
  ).toEqual(["a", "b", "z"]);
});
