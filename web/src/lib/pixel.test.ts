import { readFileSync, writeFileSync } from "node:fs";
import { afterEach, describe, expect, it, vi } from "vitest";
import {
  ICON_SIDE,
  blankDoc,
  docFrom,
  flatten,
  getPixel,
  parseHex,
  toHex,
  type PixelDoc,
  type Rgba,
} from "./pixel-doc";
import { PixelHistory, UNDO_STEPS } from "./pixel-history";
import { PALETTE, RECENT_COLOURS, loadRecent, saveRecent, withRecent } from "./pixel-palette";
import { clampSquare, shrink, type Fit, type Picture, type Square } from "./pixel-resample";
import { erase, fill, line, paint, pick } from "./pixel-tools";

const RED: Rgba = [255, 0, 0, 255];
const at = (doc: PixelDoc, x: number, y: number) => getPixel(flatten(doc), doc.side, x, y);

describe("pixel drawing", () => {
  it("starts transparent, 16×16, one layer", () => {
    const doc = blankDoc();
    expect(doc.side).toBe(ICON_SIDE);
    expect(doc.layers).toHaveLength(1);
    expect(flatten(doc).every((v) => v === 0)).toBe(true);
  });

  it("stores a hidden colour as (0,0,0,0)", () => {
    const px = new Uint8ClampedArray(ICON_SIDE * ICON_SIDE * 4);
    px.set([9, 9, 9, 0], 0);
    expect(Array.from(docFrom(px).layers[0]?.px.slice(0, 4) ?? [])).toEqual([0, 0, 0, 0]);
    expect(() => docFrom(new Uint8ClampedArray(10))).toThrow();
  });

  it("flattens visible layers bottom to top at their opacity", () => {
    const doc = blankDoc(1);
    doc.layers[0]?.px.set([0, 0, 255, 255]);
    doc.layers.push({
      id: "top",
      visible: true,
      opacity: 0.5,
      px: new Uint8ClampedArray([255, 0, 0, 255]),
    });
    expect(at(doc, 0, 0)).toEqual([128, 0, 128, 255]);
    const top = doc.layers[1];
    if (top) top.visible = false;
    expect(at(doc, 0, 0)).toEqual([0, 0, 255, 255]);
  });

  it("reads and writes hex colours", () => {
    expect(parseHex("#FF8000")).toEqual([255, 128, 0, 255]);
    expect(parseHex("#ff800080")).toEqual([255, 128, 0, 128]);
    expect(parseHex("red")).toBeUndefined();
    expect(toHex([255, 128, 0, 255])).toBe("#ff8000");
    expect(toHex([255, 128, 0, 128])).toBe("#ff800080");
  });
});

describe("pixel tools", () => {
  it("draws gapless lines", () => {
    expect(line([0, 0], [3, 1])).toEqual([
      [0, 0],
      [1, 0],
      [2, 1],
      [3, 1],
    ]);
    expect(line([2, 2], [2, 2])).toEqual([[2, 2]]);
    expect(line([0, 3], [0, 0])).toHaveLength(4);
  });

  it("paints and erases, ignoring cells outside and saying whether anything changed", () => {
    const doc = blankDoc();
    expect(
      paint(
        doc,
        [
          [1, 1],
          [-1, 0],
          [16, 2],
        ],
        RED,
      ),
    ).toBe(true);
    expect(paint(doc, [[1, 1]], RED)).toBe(false);
    expect(at(doc, 1, 1)).toEqual(RED);
    expect(erase(doc, [[1, 1]])).toBe(true);
    expect(at(doc, 1, 1)).toEqual([0, 0, 0, 0]);
  });

  it("fills only the connected area of exactly one colour", () => {
    const doc = blankDoc(4);
    paint(doc, line([2, 0], [2, 3]), RED); // a wall down column 2
    expect(fill(doc, 0, 0, [0, 0, 255, 255])).toBe(true);
    expect(at(doc, 1, 3)).toEqual([0, 0, 255, 255]);
    expect(at(doc, 3, 0)).toEqual([0, 0, 0, 0]);
    expect(fill(doc, 0, 0, [0, 0, 255, 255])).toBe(false);
    expect(fill(doc, 9, 9, RED)).toBe(false);
  });

  it("picks the colour the icon shows", () => {
    const doc = blankDoc();
    paint(doc, [[4, 5]], RED);
    expect(pick(doc, 4, 5)).toEqual(RED);
    expect(pick(doc, 16, 0)).toBeUndefined();
  });
});

describe("pixel history", () => {
  it("undoes and redoes by stroke, and forgets the future after a new stroke", () => {
    const doc = blankDoc(),
      h = new PixelHistory();
    h.begin(doc);
    paint(doc, [[0, 0]], RED);
    paint(doc, [[1, 0]], RED);
    h.end(true);
    expect(h.undo(doc)).toBe(true);
    expect(at(doc, 0, 0)).toEqual([0, 0, 0, 0]);
    expect(at(doc, 1, 0)).toEqual([0, 0, 0, 0]);
    expect(h.redo(doc)).toBe(true);
    expect(at(doc, 1, 0)).toEqual(RED);
    h.undo(doc);
    h.begin(doc);
    h.end(paint(doc, [[5, 5]], RED));
    expect(h.canRedo).toBe(false);
  });

  it("keeps no step for a stroke that changed nothing, and at most 80", () => {
    const doc = blankDoc(),
      h = new PixelHistory();
    h.begin(doc);
    h.end(false);
    expect(h.canUndo).toBe(false);
    for (let i = 0; i < UNDO_STEPS + 5; i++) {
      h.begin(doc);
      h.end(paint(doc, [[i % 16, Math.floor(i / 16)]], RED));
    }
    let steps = 0;
    while (h.undo(doc)) steps++;
    expect(steps).toBe(UNDO_STEPS);
    expect(at(doc, 4, 0)).toEqual(RED); // the first five strokes can no longer be undone
  });
});

describe("pixel palette", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("has 16 colours and keeps recent ones first, without repeats", () => {
    expect(PALETTE).toHaveLength(16);
    expect(PALETTE.every((c) => parseHex(c))).toBe(true);
    expect(withRecent(["#000000", "#ffffff"], "#FFFFFF")).toEqual(["#ffffff", "#000000"]);
    expect(withRecent([], "nope")).toEqual([]);
    const many = Array.from({ length: 20 }, (_, i) => `#0000${i.toString(16).padStart(2, "0")}`);
    expect(many.reduce<string[]>(withRecent, [])).toHaveLength(RECENT_COLOURS);
  });

  it("remembers recent colours and survives storage that fails", () => {
    const kept = new Map<string, string>();
    vi.stubGlobal("localStorage", {
      getItem: (k: string) => kept.get(k) ?? null,
      setItem: (k: string, v: string) => {
        kept.set(k, v);
      },
    });
    saveRecent(["#112233", "bad"]);
    expect(loadRecent()).toEqual(["#112233"]);
    vi.stubGlobal("localStorage", {
      getItem: () => {
        throw new Error("blocked");
      },
      setItem: () => {
        throw new Error("blocked");
      },
    });
    expect(loadRecent()).toEqual([]);
    expect(() => saveRecent(["#112233"])).not.toThrow();
  });
});

function picture(width: number, height: number, pixels: number[][]): Picture {
  return { width, height, data: new Uint8ClampedArray(pixels.flat()) };
}

describe("shrinking a picture", () => {
  it("averages colour weighted by alpha, so transparency never darkens an edge", () => {
    const src = picture(2, 1, [
      [255, 0, 0, 255],
      [0, 0, 0, 0],
    ]);
    expect(Array.from(shrink(src, "stretch", undefined, 1))).toEqual([255, 0, 0, 128]);
  });

  it("averages a whole block", () => {
    const src = picture(2, 2, [
      [0, 0, 0, 255],
      [255, 255, 255, 255],
      [255, 255, 255, 255],
      [0, 0, 0, 255],
    ]);
    expect(Array.from(shrink(src, "crop", undefined, 1))).toEqual([128, 128, 128, 255]);
  });

  it("keeps the whole picture centred on transparency for contain", () => {
    const src = picture(
      4,
      2,
      Array.from({ length: 8 }, () => [10, 20, 30, 255]),
    );
    const out = shrink(src, "contain", undefined, 4);
    expect(Array.from(out.slice(0, 4))).toEqual([0, 0, 0, 0]); // row 0 is empty
    expect(Array.from(out.slice(16, 20))).toEqual([10, 20, 30, 255]); // rows 1-2 hold the picture
    expect(Array.from(out.slice(48, 52))).toEqual([0, 0, 0, 0]);
  });

  it("keeps the square window inside the picture", () => {
    const src = picture(
      10,
      6,
      Array.from({ length: 60 }, () => [0, 0, 0, 255]),
    );
    expect(clampSquare(src, { x: 8, y: -3, size: 50 })).toEqual({ x: 8, y: 0, size: 2 });
    expect(clampSquare(src)).toEqual({ x: 2, y: 0, size: 6 });
    expect(() =>
      shrink({ width: 2, height: 2, data: new Uint8ClampedArray(3) }, "stretch"),
    ).toThrow();
  });

  it("matches the golden cases Go's GIF conversion also checks", () => {
    const url = new URL("./pixel-resample.golden.json", import.meta.url);
    const cases = goldenCases();
    if (process.env["KB_UPDATE_GOLDEN"]) {
      writeFileSync(
        url,
        JSON.stringify(
          { about: GOLDEN_ABOUT, cases: cases.map((c) => ({ ...c, want: Array.from(run(c)) })) },
          null,
          1,
        ) + "\n",
      );
    }
    const golden = JSON.parse(readFileSync(url, "utf8")) as {
      cases: (GoldenCase & { want: number[] })[];
    };
    expect(golden.cases.map((c) => c.name)).toEqual(cases.map((c) => c.name));
    for (const c of golden.cases) expect(Array.from(run(c)), c.name).toEqual(c.want);
  });
});

const GOLDEN_ABOUT =
  "Pixel Lab shrinking: area average weighted by alpha, half up. Written by pixel.test.ts with KB_UPDATE_GOLDEN=1; read by the web and Go tests.";

interface GoldenCase {
  name: string;
  width: number;
  height: number;
  data: number[];
  fit: Fit;
  square?: Square;
  side: number;
}

function run(c: GoldenCase): Uint8ClampedArray {
  return shrink(
    { width: c.width, height: c.height, data: new Uint8ClampedArray(c.data) },
    c.fit,
    c.square,
    c.side,
  );
}

// A 7×5 picture with a colour gradient, a half-transparent column and a transparent corner,
// so fractional edges, alpha weighting and rounding all show.
function goldenCases(): GoldenCase[] {
  const width = 7,
    height = 5,
    data: number[] = [];
  for (let y = 0; y < height; y++) {
    for (let x = 0; x < width; x++) {
      const alpha = x === 3 ? 128 : x > 4 && y > 2 ? 0 : 255;
      data.push((x * 37) % 256, (y * 61) % 256, (x * y * 23) % 256, alpha);
    }
  }
  const base = { width, height, data };
  return [
    { name: "stretch to 3", ...base, fit: "stretch", side: 3 },
    { name: "crop to 4", ...base, fit: "crop", side: 4 },
    { name: "contain to 4", ...base, fit: "contain", side: 4 },
    { name: "contain to 16", ...base, fit: "contain", side: 16 },
    { name: "box 3 at 2,1 to 2", ...base, fit: "box", square: { x: 2, y: 1, size: 3 }, side: 2 },
    { name: "box 4 at 3,1 to 3", ...base, fit: "box", square: { x: 3, y: 1, size: 4 }, side: 3 },
  ];
}
