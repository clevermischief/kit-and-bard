import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { ServiceItem } from "./api/types.gen";
import { DraftDetails } from "./builder-details.svelte";
import { asksDetails, chosenDetails, firstDetails, type DetailsTarget } from "./service-details";

const item: ServiceItem = {
  id: "item-17",
  source: "shelf",
  kind: "audiobook",
  title: "The Lantern Boat",
  authors: [],
  narrators: [],
  added_at: 0,
  series: "",
  seconds: 0,
  approximate: false,
  available: true,
  reason: "",
  cover_url: "/api/v1/services/1/items/item-17/cover",
  listeners: [],
  layouts: ["single"],
  parts: 0,
  files: false,
};
const song: ServiceItem = { ...item, kind: "music", cover_url: "" };
const none = { title: false, description: false, cover: false };
const target = (more: Partial<DetailsTarget> = {}): DetailsTarget => ({
  has: none,
  fresh: true,
  editing: false,
  onuse: () => undefined,
  ...more,
});

describe("a connected title's details", () => {
  it("asks for the first title, an audiobook and an edit, and lets another song go straight in", () => {
    expect(asksDetails(song, target())).toBe(true);
    expect(asksDetails(song, target({ fresh: false }))).toBe(false);
    expect(asksDetails(song, target({ fresh: false, editing: true }))).toBe(true);
    expect(asksDetails(item, target({ fresh: false }))).toBe(true);
    expect(asksDetails(item, undefined)).toBe(false); // a track of a chapter
  });

  it("ticks only what a new card does not have yet", () => {
    expect(firstDetails(item, target())).toEqual({ title: true, description: true, cover: true });
    expect(
      firstDetails(item, target({ has: { title: true, description: false, cover: true } })),
    ).toEqual({ title: false, description: true, cover: false });
    expect(firstDetails(song, target()).cover).toBe(false);
    expect(firstDetails(item, target({ fresh: false }))).toEqual(none);
    expect(firstDetails(item, undefined)).toEqual(none);
  });

  it("takes only what is ticked", () => {
    const words = Promise.resolve("words");
    expect(chosenDetails(item, { title: true, description: false, cover: true }, words)).toEqual({
      title: "The Lantern Boat",
      cover: item.cover_url,
    });
    expect(chosenDetails(song, { ...none, cover: true, description: true }, words)).toEqual({
      description: words,
    });
  });
});

describe("putting the details into a draft", () => {
  const host = () => ({
    title: "",
    description: "",
    cover: "star_green",
    limits: { title_max: 10 },
    changed: vi.fn(),
  });
  beforeEach(() => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => new Response("no", { status: 502 })),
    );
  });
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("cuts the title to the card's limit and takes the description when it arrives", async () => {
    const draft = host();
    await new DraftDetails(draft).use(
      { title: "The Lantern Boat", description: Promise.resolve("A boat.") },
      item,
    );
    expect(draft.title).toBe("The Lanter");
    expect(draft.description).toBe("A boat.");
    expect(draft.changed).toHaveBeenCalledTimes(2);
  });

  it("keeps words typed meanwhile, and what is there when the service gives none", async () => {
    const draft = host();
    let arrive: (text: string) => void = () => undefined;
    const using = new DraftDetails(draft).use(
      {
        description: new Promise((resolve) => {
          arrive = resolve;
        }),
      },
      item,
    );
    draft.description = "Mine";
    arrive("Theirs");
    await using;
    expect(draft.description).toBe("Mine");
    await new DraftDetails(draft).use({ description: Promise.resolve("") }, item);
    await new DraftDetails(draft).use({ description: Promise.reject(new Error("gone")) }, item);
    expect(draft.description).toBe("Mine");
  });

  it("keeps the card's cover and says so when the title's cannot be used", async () => {
    const draft = host(),
      details = new DraftDetails(draft);
    const using = details.use({ cover: item.cover_url }, item);
    expect(details.busy).toBe(true);
    await using;
    expect([details.busy, details.error !== "", draft.cover]).toEqual([false, true, "star_green"]);
  });

  it("drops a cover still on its way once the parent chose another", async () => {
    const draft = host(),
      details = new DraftDetails(draft);
    const using = details.use({ cover: item.cover_url }, item);
    details.forget();
    await using;
    expect([details.busy, details.error]).toEqual([false, ""]);
  });
});
