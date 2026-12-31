import { expect, it } from "vitest";
import { artCandidate, coverWords, textCandidate } from "./match";
import { productLink, shopLink } from "./review";

it("routes identical fronts, close scores and weak matches to review", () => {
  expect(
    artCandidate([
      { id: "a", score: 0.1 },
      { id: "b", score: 0.1 },
    ]),
  ).toBeNull();
  expect(artCandidate([{ id: "a", score: 0.5 }])).toBeNull();
  expect(
    artCandidate([
      { id: "a", score: 0.12 },
      { id: "b", score: 0.62 },
    ]),
  ).toBe("a");
});

it("accepts distinctive OCR words and rejects competing library titles", () => {
  const a = { id: "one", title: "Le Château" };
  expect(textCandidate("LE CHATEAU\nAUTHOR", [a])).toBe("one");
  expect(textCandidate("Le Château", [a, { ...a, id: "two" }])).toBeNull();
  expect(textCandidate("", [a])).toBeNull();
});

it("encodes the editable terms as one public regional query", () => {
  const link = shopLink("uk", "Cat & Dog", "A. Fox", true);
  expect(new URL(link).searchParams.get("q")).toBe("Cat & Dog A. Fox");
  expect(new URL(shopLink("eu", "", "Émile", false)).searchParams.get("q")).toBe("Émile");
  expect(shopLink("", "Cat", "", false)).toBe("");
  expect(shopLink("eu", "", "", true)).toBe("");
});

it("keeps public product links and discards private, credential-bearing and search links", () => {
  expect(productLink("https://eu.yotoplay.com/products/garden?utm_source=sale")).toBe(
    "https://eu.yotoplay.com/products/garden",
  );
  for (const url of [
    "https://eu.yotoplay.com/collections/library?q=Garden",
    "https://private@eu.yotoplay.com/products/garden",
    "http://home/artwork/13",
  ]) {
    expect(productLink(url)).toBe("");
  }
});

it("uses a printed byline to distinguish same-title entries and seed an unmatched listing", () => {
  const refs = [
    { id: "a", title: "The Journey", author: "Robin Field" },
    { id: "b", title: "The Journey", author: "June Park" },
  ];
  expect(textCandidate("The Journey by June Park", refs)).toBe("b");
  expect(textCandidate("By June Park", refs)).toBeNull();
  expect(coverWords("Harbour Lights\nBy June Park")).toEqual({
    title: "Harbour Lights",
    author: "June Park",
  });
  expect(coverWords("By June Park")).toEqual({ title: "", author: "June Park" });
});

const library = [
  {
    id: "garden",
    title: "Wild Trails: The Hidden Garden",
    author: "Robin Field",
    series: "Wild Trails",
  },
  {
    id: "river",
    title: "Wild Trails: The River Crossing",
    author: "Robin Field",
    series: "Wild Trails",
  },
];
it("identifies the book independently of the order of series and author, including a split, misread title", () => {
  for (const text of [
    "Robin Field\nWild Trails\nThe Hidden Garden",
    "Wild Trails\nThe Hiddan\nGarden\nRobin Field",
    "Hidden Garden",
  ]) {
    expect(textCandidate(text, library)).toBe("garden");
  }
  for (const text of ["Robin Field", "Wild Trails", "Wild Trails\nRobin Field", "Hidden"])
    expect(textCandidate(text, library)).toBeNull();
});
it("reads a different book from known cover credits in either position", () => {
  for (const text of [
    "Robin Field\nWild Trails\nThe Last Lantern",
    "Wild Trails\nThe Last Lantern\nRobin Field",
  ]) {
    expect(coverWords(text, library)).toEqual({ title: "The Last Lantern", author: "Robin Field" });
  }
  expect(coverWords("Robin Field", library)).toEqual({ title: "", author: "Robin Field" });
  expect(coverWords("Byron Bay")).toEqual({ title: "Byron Bay", author: "" });
});
it("chooses a prominent wrapped title above or below smaller unlabelled lettering", () => {
  const lines = [
    { text: "June Park", top: 0, height: 14, confidence: 95 },
    { text: "Tall Tales", top: 50, height: 16, confidence: 96 },
    { text: "The Last", top: 105, height: 30, confidence: 95 },
    { text: "Lantern", top: 141, height: 32, confidence: 96 },
  ];
  expect(coverWords("", [], lines).title).toBe("The Last Lantern");
});
it("requires the correct number for numbered books with shared series artwork", () => {
  const refs = [1, 2].map((n) => ({
    id: String(n),
    series: "Wild Trails",
    title: "Wild Trails Book " + n,
  }));
  expect(textCandidate("Book 2\nWild Trails", refs)).toBe("2");
  expect(textCandidate("Wild Trails", refs)).toBeNull();
});
