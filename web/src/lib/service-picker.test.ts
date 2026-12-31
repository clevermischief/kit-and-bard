import { describe, expect, it } from "vitest";
import type { ServiceItem, ServiceItems, ServiceSource } from "./api/types.gen";
import {
  ANYONE,
  EACH,
  WHOLE,
  asksFirst,
  asksListener,
  filterItems,
  firstChoice,
  kindChips,
  layoutFor,
  listFor,
  listenerToSend,
  offersParts,
  pickedStreams,
  sortChoices,
  sortItems,
  sourceChips,
} from "./service-picker";

function item(id: string, change: Partial<ServiceItem> = {}): ServiceItem {
  return {
    id,
    source: "shelf",
    kind: "audiobook",
    title: id,
    authors: [],
    narrators: [],
    added_at: 0,
    series: "",
    seconds: 0,
    approximate: false,
    available: true,
    reason: "",
    cover_url: "",
    listeners: [],
    layouts: ["single"],
    parts: 0,
    files: false,
    ...change,
  };
}

const sam = { id: "listener-1", label: "Sam" },
  alex = { id: "listener-2", label: "Alex" };
const lantern = item("item-17", {
  title: "The Lantern Boat",
  authors: ["Alex Reed"],
  narrators: ["Robin Lane"],
  series: "The River Books #2",
  listeners: [sam, alex],
});
const songs = item("item-18", {
  source: "tunes",
  kind: "music",
  title: "Harbour Songs",
  authors: ["The Tide Band"],
});
const loan = item("item-19", { source: "tunes", title: "The Returned Loan", available: false });
const cafe = item("item-20", {
  source: "tunes",
  kind: "podcast",
  title: "Café Stories",
  authors: ["Zoë Brontë"],
});
const all = [lantern, songs, loan, cafe];
const ids = (items: ServiceItem[]) => items.map((i) => i.id);
const filter = (source = "", kind = "", query = "") => ({ source, kind, query });

describe("the order of a connected service's titles", () => {
  const day = (date: string) => Date.parse(`${date}T12:00:00Z`);
  const ten = item("ten", { title: "Harbour Tales 10", added_at: day("2026-11-02") });
  const two = item("two", { title: "Harbour Tales 2", added_at: day("2026-12-19") });
  const boat = item("boat", { title: "The Anchor", added_at: day("2025-03-01") });
  const undatedZ = item("z", { title: "Zebra Songs" });
  const undatedA = item("a", { title: "acorn songs" });
  const given = [undatedZ, ten, undatedA, boat, two];

  it("puts the newest or the oldest first, and titles without a date last by name", () => {
    expect(ids(sortItems(given, "newest"))).toEqual(["two", "ten", "boat", "a", "z"]);
    expect(ids(sortItems(given, "oldest"))).toEqual(["boat", "ten", "two", "a", "z"]);
  });

  it("orders names as a shelf does: no leading The, numbers by size, capitals ignored", () => {
    expect(ids(sortItems(given, "az"))).toEqual(["a", "boat", "two", "ten", "z"]);
    expect(ids(sortItems(given, "za"))).toEqual(["z", "ten", "two", "boat", "a"]);
  });

  it("leaves the list it was given alone, and orders titles added together by name", () => {
    const before = ids(given);
    sortItems(given, "za");
    expect(ids(given)).toEqual(before);
    const twins = [item("b", { title: "B", added_at: 5 }), item("a", { title: "A", added_at: 5 })];
    expect(ids(sortItems(twins, "newest"))).toEqual(["a", "b"]);
  });

  it("offers dates only where a title has one", () => {
    expect(sortChoices(given)).toEqual(["newest", "oldest", "az", "za"]);
    expect(sortChoices([undatedA, undatedZ])).toEqual(["az", "za"]);
    expect(sortChoices([])).toEqual(["az", "za"]);
  });
});

describe("the connected-service picker's chips and search", () => {
  it("offers source and kind chips only when there is a choice", () => {
    const shelf: ServiceSource = {
      id: "shelf",
      name: "Home bookshelf",
      kinds: ["audiobook"],
      icon_url: "",
    };
    const tunes: ServiceSource = {
      id: "tunes",
      name: "Tunes",
      kinds: ["audiobook", "music"],
      icon_url: "",
    };
    expect(sourceChips([shelf, tunes]).map((s) => s.name)).toEqual(["Home bookshelf", "Tunes"]);
    expect(sourceChips([shelf])).toEqual([]);
    expect(sourceChips([])).toEqual([]);
    // Kinds come from the titles listed, in the profile's order, not the order they arrive in.
    expect(kindChips([cafe, songs, lantern])).toEqual(["audiobook", "music", "podcast"]);
    expect(kindChips([lantern, loan])).toEqual([]);
    expect(kindChips([])).toEqual([]);
  });

  it("filters by source and by kind", () => {
    expect(ids(filterItems(all, filter()))).toEqual(["item-17", "item-18", "item-19", "item-20"]);
    expect(ids(filterItems(all, filter("tunes")))).toEqual(["item-18", "item-19", "item-20"]);
    expect(ids(filterItems(all, filter("", "audiobook")))).toEqual(["item-17", "item-19"]);
    expect(ids(filterItems(all, filter("tunes", "audiobook")))).toEqual(["item-19"]);
    expect(filterItems(all, filter("shelf", "music"))).toEqual([]);
    expect(filterItems(all, filter("nowhere"))).toEqual([]);
  });

  it("searches titles, series, authors and narrators, forgiving accents and a small typo", () => {
    expect(ids(filterItems(all, filter("", "", "lantern")))).toEqual(["item-17"]);
    expect(ids(filterItems(all, filter("", "", "tide band")))).toEqual(["item-18"]); // an author
    expect(ids(filterItems(all, filter("", "", "robin")))).toEqual(["item-17"]); // a narrator
    expect(ids(filterItems(all, filter("", "", "river books")))).toEqual(["item-17"]); // a series
    expect(ids(filterItems(all, filter("", "", "cafe bronte")))).toEqual(["item-20"]);
    expect(ids(filterItems(all, filter("", "", "lantren")))).toEqual(["item-17"]);
    expect(ids(filterItems(all, filter("", "", "   ")))).toEqual(ids(all));
    expect(filterItems(all, filter("", "", "dragons"))).toEqual([]);
    // The search narrows what the chips left; it never brings back another source's title.
    expect(filterItems(all, filter("tunes", "", "lantern"))).toEqual([]);
    expect(ids(filterItems(all, filter("tunes", "music", "harbour")))).toEqual(["item-18"]);
    // An id is never searched: it means nothing to a parent.
    expect(filterItems(all, filter("", "", "item-17"))).toEqual([]);
  });

  it("reads one source on its own only when the whole list was cut short", () => {
    const whole: ServiceItems = { items: all, truncated: false, max: 2000 },
      cut: ServiceItems = { items: all, truncated: true, max: 2000 };
    expect(listFor(whole, "")).toBe("whole");
    expect(listFor(whole, "tunes")).toBe("whole");
    expect(listFor(cut, "")).toBe("whole");
    expect(listFor(cut, "tunes")).toBe("source");
  });
});

describe("who a picked title is for, and what goes into the draft", () => {
  it("asks who a title is for whenever it lists a listener, the first one chosen", () => {
    expect(asksListener(lantern)).toBe(true);
    expect(firstChoice(lantern)).toBe("listener-1");
    // One listener is named too, and chosen to begin with.
    const one = item("one", { listeners: [sam] });
    expect(asksListener(one)).toBe(true);
    expect(asksFirst(one)).toBe(true);
    expect(firstChoice(one)).toBe("listener-1");
    expect(asksListener(songs)).toBe(false);
    expect(firstChoice(songs)).toBe(ANYONE);
  });

  it("sends the chosen listener, or none", () => {
    expect(listenerToSend(lantern, "listener-1")).toBe("listener-1");
    expect(listenerToSend(lantern, "listener-2")).toBe("listener-2");
    // The last choice, whoever's player it is, sends no listener.
    expect(listenerToSend(lantern, ANYONE)).toBe("");
    // A listener the title does not list is never sent.
    expect(listenerToSend(lantern, "listener-9")).toBe("");
    // One listener is sent when chosen; with none the question is skipped and none is sent.
    expect(listenerToSend(item("one", { listeners: [sam] }), "listener-1")).toBe("listener-1");
    expect(listenerToSend(item("one", { listeners: [sam] }), ANYONE)).toBe("");
    expect(listenerToSend(songs, "listener-1")).toBe("");
  });

  it("asks for one address for the whole title when the title offers it", () => {
    expect(layoutFor(lantern)).toBe("single");
    expect(layoutFor(item("both", { layouts: ["per_part", "single"] }))).toBe("single");
    expect(layoutFor(item("parts", { layouts: ["per_part"] }))).toBe("per_part");
    expect(layoutFor(item("none", { layouts: [] }))).toBe("single");
  });

  it("asks whether a title goes in as one stream or one for each chapter only when it offers both", () => {
    const book = item("book", { layouts: ["single", "per_part"], parts: 3 });
    expect(offersParts(book)).toBe(true);
    expect(asksFirst(book)).toBe(true);
    expect(offersParts(item("parts", { layouts: ["per_part"] }))).toBe(false);
    expect(offersParts(songs)).toBe(false);
    expect(asksFirst(songs)).toBe(false);
    expect(asksFirst(lantern)).toBe(true); // asked for its listeners
    expect(asksFirst(item("nobody", { listeners: [] }))).toBe(false);
    expect(layoutFor(book, EACH)).toBe("per_part");
    expect(layoutFor(book, WHOLE)).toBe("single");
    expect(layoutFor(book)).toBe("single");
    // A layout the title does not offer is never sent.
    expect(layoutFor(songs, EACH)).toBe("single");
  });

  it("puts each address into the draft with a title that fits a card", () => {
    const streams = [
      { title: "Opening", url: "https://audio.example/s/a", format: "mp3" },
      { title: "  ", url: "https://audio.example/s/b", format: "" },
    ];
    expect(pickedStreams(lantern, streams, 140)).toEqual([
      { title: "Opening", url: "https://audio.example/s/a", format: "mp3" },
      { title: "The Lantern Boat", url: "https://audio.example/s/b", format: "" }, // no title of its own: the title's
    ]);
    // Cut by characters, as the server counts them, so an emoji is one.
    expect(
      pickedStreams(
        lantern,
        [{ title: "🎧".repeat(5) + "abc", url: "https://audio.example/s/c", format: "aac" }],
        6,
      )[0]?.title,
    ).toBe("🎧🎧🎧🎧🎧a");
    expect(pickedStreams(lantern, [], 140)).toEqual([]);
  });
});
