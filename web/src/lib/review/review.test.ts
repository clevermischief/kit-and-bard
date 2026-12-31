import { afterEach, describe, expect, it, vi } from "vitest";
import type { LibraryCard, ListeningCard, ListeningReport } from "../api/types.gen";
import { addDays } from "../listening-period";
import { coverOf, gatherLooks, ArtShelf } from "./art";
import {
  AMBER,
  CREAM,
  lightestBlock,
  NIGHT,
  over,
  ratio,
  SMALL,
  themeFor,
  washFor,
  type Colour,
} from "./contrast";
import { countdown, LENGTH, pile } from "./countdown";
import { HEIGHTS, WIDTH, type Look, type Shape } from "./pen";
import { drawPicture } from "./render";
import {
  backgroundIDs,
  chosenCards,
  hasEnough,
  offeredCards,
  picturesFor,
  REVIEW_CARDS,
  startingChoices,
  type Scene,
} from "./scene";

const SHAPES: Shape[] = ["story", "post", "square"];
const choices = startingChoices("Our family");

function card(n: number, over: Partial<ListeningCard> = {}): ListeningCard {
  return {
    card_id: `card${n}`,
    title: `The very long title of story number ${n}`,
    milliseconds: (20 - n) * 600000,
    days: 3,
    finishes: n % 3 === 0 ? n : 0,
    reached: 4,
    chapters: 11,
    first_play: n % 2 === 0,
    weeks_running: n,
    hidden: false,
    ...over,
  };
}

function report(kind: "week" | "month" | "year", cards = 12): ListeningReport {
  const first = { week: "2026-11-30", month: "2026-11-01", year: "2026-01-01" }[kind],
    last = { week: "2026-12-06", month: "2026-11-30", year: "2026-12-31" }[kind],
    days = [];
  for (let day = first; day <= last; day = addDays(day, 1))
    days.push({
      day,
      milliseconds: (Number(day.slice(8)) % 5) * 1234567,
      cards: 2,
      card_id: `card${Number(day.slice(8)) % 10}`,
    });
  const span = {
    first: "2026-11-09",
    last: "2026-11-15",
    milliseconds: 36000000,
    cards: 5,
    sessions: 9,
    finished: 2,
  };
  return {
    timezone: "UTC",
    today: "2027-01-01",
    first,
    last,
    running: false,
    tracked_from: "2025-03-02",
    milliseconds: 99 * 3600000,
    days_counted: days.length,
    days_listened: 6,
    average_ms: 4260000,
    days_in_a_row: 4,
    row_running: true,
    chapters: 47,
    cards,
    sessions: 14,
    finished: 3,
    first_plays: true,
    rows_covered: true,
    days,
    top_day: { day: "2026-12-05", milliseconds: 8040000, cards: 4, card_id: "card1" },
    top_week: span,
    top_month: span,
    previous: span,
    played: Array.from({ length: cards }, (_, i) => card(i)),
    hours: Array.from({ length: 24 }, (_, i) => i * 60000),
    players: [
      { player_id: "a", name: "Kitchen", milliseconds: 9000000, card_id: "card1" },
      { player_id: "b", name: "Bedroom", milliseconds: 500000, card_id: "card2" },
    ],
    repeats: [1, 2, 3].map((n) => ({
      card_id: `card${n}`,
      key: "01",
      title: `Chapter title ${n}`,
      plays: 12 - n,
    })),
    calendar: [],
  };
}

/** A canvas that knows only the colour of its covers and how wide letters roughly are. */
function canvas(covers: Colour) {
  const outside: string[] = [];
  const size = { now: 16 };
  const gradient = { addColorStop: () => {} };
  const ctx = {
    canvas: null as unknown,
    letterSpacing: "",
    fillStyle: "" as unknown,
    scaled: 1,
    set font(value: string) {
      size.now = Number(/([\d.]+)px/.exec(value)?.[1] ?? 0);
    },
    scale(x: number) {
      if (this.scaled === 1) this.scaled = x;
    },
    getTransform() {
      return { a: this.scaled };
    },
    measureText: (text: string) => ({ width: [...text].length * size.now * 0.55 }),
    fillText(text: string, _x: number, y: number) {
      if (!Number.isFinite(y) || Number.isNaN(_x)) outside.push(text);
    },
    createLinearGradient: () => gradient,
    createRadialGradient: () => gradient,
    getImageData: (_x: number, _y: number, width: number, height: number) => {
      const data = new Uint8ClampedArray(width * height * 4);
      for (let i = 0; i < data.length; i += 4) data.set([...covers, 255], i);
      return { data };
    },
  };
  const proxy = new Proxy(ctx, {
    get: (target, key) => (key in target ? (Reflect.get(target, key) as unknown) : () => {}),
    set: (target, key, value) => Reflect.set(target, key, value),
  });
  const element = { width: 0, height: 0, getContext: () => proxy } as unknown as HTMLCanvasElement;
  ctx.canvas = element;
  return { element, outside, ctx: proxy as unknown as CanvasRenderingContext2D };
}

function scene(
  kind: "week" | "month" | "year",
  change: Partial<Scene["choices"]> = {},
  cards = 12,
): Scene {
  const image = { width: 100, height: 158 } as ImageBitmap;
  const looks = new Map<string, Look>(
    Array.from({ length: cards }, (_, i) => [
      `card${i}`,
      { id: `card${i}`, title: `The very long title of story number ${i}`, image },
    ]),
  );
  return {
    report: report(kind, cards),
    kind,
    period: "Week in review · 30 Nov – 6 Dec 2026",
    choices: { ...choices, ...change },
    looks,
    unknown: "A card we don't know",
    icon: image,
  };
}

afterEach(() => vi.unstubAllGlobals());

describe("words on review pictures", () => {
  const grounds: [string, Colour][] = [
    ["white", [255, 255, 255]],
    ["black", [0, 0, 0]],
    ["mid grey", [128, 128, 128]],
    ["brand amber", AMBER],
  ];
  it.each(grounds)("pass WCAG AA over %s covers, on every picture, shape and kind", (_, colour) => {
    vi.stubGlobal("document", { createElement: () => canvas(colour).element });
    for (const kind of ["week", "month", "year"] as const)
      for (const shape of SHAPES)
        for (const name of offeredCards(kind)) {
          const board = canvas(colour),
            words = drawPicture(
              board.element,
              name,
              scene(kind, { note: "The week of the long drive" }),
              shape,
              360,
            );
          expect(words.length, `${name} ${shape}`).toBeGreaterThan(3);
          expect(
            words.filter((word) => word.ratio < word.least),
            `${name} ${shape} ${kind}`,
          ).toEqual([]);
          expect(board.outside).toEqual([]);
        }
  });

  it("holds the same cover through the first second and leaves the winner on the final still", () => {
    vi.stubGlobal("document", { createElement: () => canvas([0, 0, 0]).element });
    for (const shape of SHAPES) {
      const current = scene("week"),
        run = countdown(canvas([0, 0, 0]).ctx, current, shape);
      run.draw(0);
      const opening = run.pen.words.map((word) => word.text);
      expect(opening).toContain("Our top 10 listening cards");
      expect(opening).toContain(current.period);
      run.draw(999);
      expect(run.pen.words.map((word) => word.text)).toEqual(opening);
      run.draw(LENGTH);
      expect(run.pen.words.map((word) => word.text)).not.toContain("Our top 10 listening cards");
    }
  });

  it("holds at every moment of the countdown", () => {
    vi.stubGlobal("document", { createElement: () => canvas([255, 255, 255]).element });
    const run = countdown(canvas([255, 255, 255]).ctx, scene("year"), "story");
    for (let t = 0; t <= LENGTH; t += 100) {
      run.draw(t);
      expect(
        run.pen.words.filter((word) => word.ratio < word.least),
        String(t),
      ).toEqual([]);
    }
  });

  it("washes light covers more than dark ones, and never past its limits", () => {
    const white = washFor([255, 255, 255]),
      black = washFor([0, 0, 0]);
    expect(white).toBeGreaterThan(black);
    expect(black).toBe(0.55);
    expect(white).toBeLessThanOrEqual(0.95);
    for (const ground of [white, black].map((wash, i) =>
      over(NIGHT, wash, i ? [0, 0, 0] : [255, 255, 255]),
    )) {
      expect(ratio(CREAM, ground)).toBeGreaterThanOrEqual(SMALL);
      expect(ratio(AMBER, ground)).toBeGreaterThanOrEqual(SMALL);
    }
    const light = themeFor(CREAM);
    expect(light.dark).toBe(false);
    expect(
      Math.min(ratio(light.words, CREAM), ratio(light.accent, CREAM), ratio(light.kit, CREAM)),
    ).toBeGreaterThanOrEqual(SMALL);
  });

  it("finds a light cover among dark ones", () => {
    const pixels = new Uint8ClampedArray(20 * 20 * 4);
    for (let y = 12; y < 18; y++)
      for (let x = 12; x < 18; x++) pixels.set([255, 255, 255, 255], (y * 20 + x) * 4);
    expect(lightestBlock(pixels, 20, 20, 6)).toEqual([255, 255, 255]);
  });
});

describe("which pictures show", () => {
  it("uses the usual set, the saved one, and nothing a kind does not offer", () => {
    expect(chosenCards("week", [])).toEqual([
      "summary",
      "countdown",
      "top_day",
      "days",
      "finished",
    ]);
    expect(chosenCards("year", ["when", "days", "nonsense", "summary"])).toEqual([
      "when",
      "summary",
    ]);
    expect(offeredCards("week")).not.toContain("calendar");
    expect(new Set(REVIEW_CARDS).size).toBe(15); // the server's list, internal/listening/model.go
  });

  it("puts Top card and Top five in the countdown's place under ten cards", () => {
    expect(picturesFor(["summary", "countdown", "top_five"], report("week", 9), choices)).toEqual([
      "summary",
      "top_card",
      "top_five",
    ]);
    expect(picturesFor(["countdown"], report("week", 10), choices)).toEqual(["countdown"]);
    expect(picturesFor(["countdown"], report("week", 2), choices)).toEqual([]);
    const hidden = {
      ...report("week", 10),
      played: [...report("week", 9).played, card(10, { hidden: true, card_id: "", title: "" })],
    };
    expect(hasEnough("countdown", hidden, choices)).toBe(false);
  });

  it("leaves out pictures that would name cards when titles are off", () => {
    expect(
      picturesFor(["summary", "countdown", "finished", "when"], report("week"), { titles: false }),
    ).toEqual(["summary", "when"]);
    expect(backgroundIDs(scene("week", { titles: false }))).toEqual([]);
  });

  it("shows nothing for a silent period", () => {
    expect(picturesFor(["summary"], { ...report("week"), milliseconds: 0 }, choices)).toEqual([]);
  });
});

describe("covers and titles", () => {
  const art = `/api/v1/artwork/${"a".repeat(64)}/tile1`,
    photo = `/api/v1/card-photos/${"b".repeat(64)}`;
  const library = (over: Partial<LibraryCard>): LibraryCard => ({
    id: "card1",
    title: "Grandma reads",
    cover_url: art,
    kind: "official",
    author: "",
    series: "",
    description: "",
    duration: null,
    added_at: null,
    changed_at: null,
    played_at: null,
    ...over,
  });

  it("draws only the server's digital copies", () => {
    expect(coverOf(library({}))).toBe(art);
    expect(coverOf(library({ cover_url: "https://cdn.yoto.io/x.jpg" }))).toBe("");
    expect(coverOf(library({ cover_url: photo, photo_url: photo }))).toBe("");
    expect(coverOf(library({ cover_url: photo, photo_url: photo, digital_cover_url: art }))).toBe(
      art,
    );
  });

  it("names and draws the family's own cards like any other", async () => {
    const shelf = new ArtShelf(),
      get = vi.spyOn(shelf, "get").mockResolvedValue(null),
      own = new Map([["card1", library({ kind: "myo" })]]);
    const open = await gatherLooks(
      shelf,
      [
        { id: "card1", title: "" },
        { id: "gone", title: "Lost" },
      ],
      own,
    );
    expect(open.get("card1")).toMatchObject({ title: "Grandma reads", withheld: false });
    expect(get).toHaveBeenCalled();
    expect(open.get("gone")).toMatchObject({
      title: "A card we don't know",
      image: null,
      withheld: true,
    });
  });
});

describe("the pile", () => {
  it.each([10, 25, 87, 150, 400])(
    "fills a story with %i cards, all down before the count starts",
    (count) => {
      const height = HEIGHTS.story,
        { width, cards } = pile(count, height),
        tall = width * 1.58;
      expect(cards.length).toBeGreaterThanOrEqual(Math.min(150, count));
      expect(cards.length).toBeLessThanOrEqual(150);
      expect(Math.max(...cards.map((fallen) => fallen.at))).toBeLessThan(3250 - 520);
      let covered = 0,
        points = 0;
      for (let x = 15; x < WIDTH; x += 30)
        for (let y = 15; y < height; y += 30) {
          points++;
          if (
            cards.some((c) => inside(x - c.x - width / 2, y - c.y - tall / 2, c.turn, width, tall))
          )
            covered++;
        }
      expect(covered / points).toBeGreaterThan(0.93);
    },
  );
});

function inside(x: number, y: number, ...[turn, width, tall]: [number, number, number]): boolean {
  const angle = (-turn * Math.PI) / 180,
    px = x * Math.cos(angle) - y * Math.sin(angle),
    py = x * Math.sin(angle) + y * Math.cos(angle);
  return Math.abs(px) <= width / 2 && Math.abs(py) <= tall / 2;
}
