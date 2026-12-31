import { describe, expect, it } from "vitest";
import { CARD, firstPlace, heightOf } from "./cover-design";
import type { CoverPicture } from "./cover-draw";
import {
  WHOLE,
  arrange,
  aspectOf,
  dragCorner,
  firstLayer,
  fitCrop,
  fromUpright,
  hidesCard,
  keepTurn,
  layerAt,
  layoutOf,
  layoutsFor,
  moveCrop,
  placeOf,
  reach,
  readDesign,
  recrop,
  replaced,
  reshape,
  settled,
  snapTurn,
  swapped,
  withMore,
  without,
  writeLayer,
  type CoverSource,
  type Layer,
} from "./cover-layers";

// Only the picture's shape matters here, so a source needs no canvas.
const source = (aspect: number): CoverSource => ({
  picture: { aspect } as CoverPicture,
  blob: new Blob(),
});
const layers = (n: number): Layer[] => Array.from({ length: n }, () => firstLayer(source(1)));
const at = <T>(list: readonly T[], i: number): T => {
  const item = list[i];
  if (item === undefined) throw new Error("missing");
  return item;
};

describe("crops", () => {
  it("take the largest part of a shape, about the part shown", () => {
    expect(fitCrop(WHOLE, 2, 1)).toEqual({ x: 0.25, y: 0, width: 0.5, height: 1 });
    expect(fitCrop({ x: 0.8, y: 0, width: 0.2, height: 1 }, 2, 1)).toEqual({
      x: 0.5,
      y: 0,
      width: 0.5,
      height: 1,
    });
  });

  it("follow a corner, stay in the picture and can keep their shape", () => {
    const crop = { x: 0.2, y: 0.2, width: 0.4, height: 0.4 };
    const free = dragCorner(crop, "bottom-right", 0.1, -0.1);
    expect([free.x, free.y]).toEqual([0.2, 0.2]);
    expect(free.width).toBeCloseTo(0.5);
    expect(free.height).toBeCloseTo(0.3);
    for (const corner of ["top-left", "top-right", "bottom-left", "bottom-right"] as const) {
      for (const [dx, dy] of [
        [9, 9],
        [-9, -9],
        [0.1, -0.02],
        [-0.3, 0],
      ] as const) {
        for (const ratio of [undefined, 0.7, 3]) {
          const c = dragCorner(crop, corner, dx, dy, ratio);
          expect(Math.min(c.x, c.y)).toBeGreaterThanOrEqual(-1e-9);
          expect(Math.max(c.x + c.width, c.y + c.height)).toBeLessThanOrEqual(1 + 1e-9);
          expect(Math.min(c.width, c.height)).toBeGreaterThan(0.04);
          if (ratio) expect(c.width / c.height).toBeCloseTo(ratio);
        }
      }
    }
    expect(moveCrop(crop, 9, -9)).toEqual({ x: 0.6, y: 0, width: 0.4, height: 0.4 });
  });

  it("keep a tile's size when the shape stays, and the picture's scale when it does not", () => {
    const tile = at(arrange(layers(4), "tiles"), 0),
      smaller = { x: tile.crop.x, y: 0, width: tile.crop.width / 2, height: tile.crop.height / 2 };
    expect(recrop(tile, smaller).place).toEqual(tile.place);
    expect(
      recrop(firstLayer(source(1)), { x: 0, y: 0, width: 0.5, height: 1 }).place.width,
    ).toBeCloseTo(0.5);
  });
});

describe("turning, flipping and shapes", () => {
  it("keep a turn within one circle and pull it straight", () => {
    expect([keepTurn(270), keepTurn(-180), keepTurn(540), keepTurn(-200)]).toEqual([
      -90, 180, 180, 160,
    ]);
    expect([snapTurn(88), snapTurn(2), snapTurn(45), snapTurn(-91.5)]).toEqual([90, 0, 45, -90]);
  });

  it("treat a picture on its side by the shape it has there", () => {
    const wide = { ...firstLayer(source(2)), turn: 90 },
      put = settled(wide, fromUpright(wide, firstPlace(0.5)), false);
    expect(placeOf(put).width).toBeCloseTo(firstPlace(0.5).width);
    expect(put.place.width).toBeCloseTo(2 * firstPlace(0.5).width);
  });

  it("start a circle, heart or star from a square part", () => {
    const wide = { ...firstLayer(source(2)), place: { x: 0.5, y: 0.5, width: 1 } },
      round = reshape(wide, "circle");
    expect(aspectOf(round)).toBeCloseTo(1);
    expect(round.place.width).toBeCloseTo(0.5); // as tall as the picture was
    expect(reshape(wide, "rounded").crop).toEqual(WHOLE);
  });

  it("are found under a finger, the topmost first", () => {
    const back = { ...firstLayer(source(1)), place: { x: 0.5, y: 0.5, width: 0.8 } },
      front = { ...firstLayer(source(6)), place: { x: 0.5, y: 0.5, width: 0.6 }, turn: 90 };
    expect(layerAt([back, front], 0.5, 0.5 + 0.25 * CARD)).toBe(1); // along the turned strip
    expect(layerAt([back, front], 0.75, 0.5)).toBe(0); // where the strip was before it was turned
    expect(layerAt([back, front], 0.02, 0.02)).toBe(-1);
  });
});

describe("several pictures", () => {
  it("fit every layout for two to nine, all of it on the card", () => {
    for (let n = 2; n <= 9; n++) {
      expect(layoutsFor(n)).toContain("tiles");
      for (const layout of layoutsFor(n)) {
        const placed = arrange(layers(n), layout);
        expect(layoutOf(placed)).toBe(layout);
        if (layout === "pile") continue;
        let area = 0;
        for (const layer of placed) {
          const high = heightOf(layer.place.width, aspectOf(layer));
          area += layer.place.width * high;
          expect(layer.place.x - layer.place.width / 2).toBeGreaterThan(-1e-6);
          expect(layer.place.y - high / 2).toBeGreaterThan(-1e-6);
          expect(layer.place.y + high / 2).toBeLessThan(1 + 1e-6);
        }
        if (layout === "words") expect(reach(placed).top).toBeGreaterThanOrEqual(0.2 - 1e-6);
        else expect(area).toBeCloseTo(1);
        expect(hidesCard(placed)).toBe(layout !== "words");
      }
    }
    expect(layoutsFor(1)).toEqual([]);
  });

  it("go on in their layout when one comes or goes", () => {
    const two = withMore(layers(1), [source(1)]);
    expect(layoutOf(two)).toBe("tiles");
    const words = withMore(arrange(two, "words"), [source(1), source(2)]);
    expect(layoutOf(words)).toBe("words");
    expect(layoutOf(without(words, 0))).toBe("words");
    expect(layoutOf(without(arrange(layers(3), "lead"), 0))).toBe("tiles"); // two have no large one
    expect(at(without(two, 1), 0).place).toEqual(firstPlace(1));
    const moved = two.map((layer, i) => (i ? layer : { ...layer, turn: 12 }));
    expect(withMore(moved, [source(1)]).slice(0, 2)).toEqual(moved); // an arrangement of the parent's own stays
  });

  it("swap and replace without moving the places", () => {
    const tiles = withMore([firstLayer(source(1))], [source(2), source(0.5)]),
      after = swapped(tiles, 0, 2);
    expect(layoutOf(after)).toBe("tiles");
    expect(at(after, 0).source.picture.aspect).toBe(0.5);
    expect(layoutOf(replaced(tiles, 1, source(3)))).toBe("tiles");
    expect(at(replaced(layers(1), 0, source(2)), 0).place).toEqual(firstPlace(2));
  });
});

describe("a kept design", () => {
  const digest = "a".repeat(64);
  const layer: Layer = {
    ...firstLayer(source(1)),
    turn: -12.5,
    flip: true,
    crop: { x: 0.1, y: 0, width: 0.5, height: 1 },
    shape: "star",
  };
  const design = {
    version: 1,
    background: { kind: "blend", colour: "#ffffff" },
    pictures: [writeLayer(layer, digest)],
    texts: [],
  };
  it("is read back as it was made", () => {
    const { place, turn, flip, crop, shape } = layer;
    expect(readDesign(design)).toEqual({
      background: { kind: "blend", colour: "#ffffff" },
      pictures: [{ picture: digest, place, turn, flip, crop, shape }],
    });
  });
  it("is refused when it is not one this editor made", () => {
    const one = at(design.pictures, 0);
    expect(() => readDesign({ ...design, version: 2 })).toThrow();
    expect(() =>
      readDesign({ ...design, background: { kind: "stars", colour: "#ffffff" } }),
    ).toThrow();
    expect(() => readDesign({ ...design, pictures: [] })).toThrow();
    for (const bad of [{ shape: "blob" }, { crop_width: 2 }, { turn: 400 }, { picture: "../x" }])
      expect(() => readDesign({ ...design, pictures: [{ ...one, ...bad }] })).toThrow();
  });
});
