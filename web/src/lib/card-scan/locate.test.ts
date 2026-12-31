import { describe, expect, it } from "vitest";
import { agreementOf, greyGrid, lookalikeWeights, tileScores, TILES } from "./agreement";
import type { Pair } from "./align";
import { referencePoints, scenePoints } from "./keypoints";
import { locateCards, type CoverIndex } from "./locate";
import { placements } from "./placements";
import { buckets, type Print } from "./point-index";
import { FINGERPRINT, pack, unpack } from "./print-store";

interface Picture {
  width: number;
  height: number;
  data: Uint8ClampedArray;
}
function random(seed: number) {
  let state = seed >>> 0;
  return () => {
    state = (Math.imul(state, 1664525) + 1013904223) >>> 0;
    return state / 4294967296;
  };
}
function blank(width: number, height: number, grey = 200): Picture {
  return { width, height, data: new Uint8ClampedArray(width * height * 4).fill(grey) };
}
// Invented artwork: coloured rectangles inside one band of the picture.
function paint(image: Picture, seed: number, top: number, bottom: number) {
  const next = random(seed);
  for (let n = 0; n < 90; n++) {
    const x0 = Math.floor(next() * image.width),
      y0 = Math.floor(top + next() * (bottom - top)),
      w = 4 + Math.floor(next() * 34),
      h = 3 + Math.floor(next() * 26),
      colour = [next() * 255, next() * 255, next() * 255];
    for (let y = y0; y < Math.min(bottom, y0 + h); y++)
      for (let x = x0; x < Math.min(image.width, x0 + w); x++)
        for (let c = 0; c < 3; c++) image.data[4 * (y * image.width + x) + c] = colour[c] ?? 0;
  }
  return image;
}
// Two covers of one series share the top 40% and differ below it.
function cover(seed: number) {
  return paint(paint(blank(160, 250), 7, 0, 100), seed, 100, 250);
}
// Draw a cover into a photo at 1.5 times its size, darker and lower in contrast.
function photograph(art: Picture, left: number, top: number) {
  const scene = blank(640, 480, 120);
  for (let y = 0; y < art.height * 1.5; y++)
    for (let x = 0; x < art.width * 1.5; x++)
      for (let c = 0; c < 3; c++) {
        const source =
          art.data[4 * (Math.floor(y / 1.5) * art.width + Math.floor(x / 1.5)) + c] ?? 0;
        scene.data[4 * ((top + y) * scene.width + left + x) + c] = 30 + 0.6 * source;
      }
  return scene;
}
function library(pictures: Picture[]): CoverIndex {
  const prints: Print[] = pictures.map((image, i) => ({
    ids: ["card-" + i],
    anchors: referencePoints(image as ImageData),
    grid: greyGrid(image),
  }));
  return { prints, buckets: buckets(prints), weights: lookalikeWeights(prints.map((p) => p.grid)) };
}

describe("picture agreement", () => {
  const one = greyGrid(cover(11)),
    two = greyGrid(cover(22));
  it("does not depend on brightness or contrast", () => {
    const dim = one.map((v) => Math.round(20 + 0.5 * v));
    expect(agreementOf(tileScores(dim, one), undefined).whole).toBe(1);
  });
  it("judges a series cover on the parts that differ from its look-alikes", () => {
    const [weights] = lookalikeWeights([one, two]);
    expect(weights?.length).toBe(TILES);
    expect(weights?.[0]).toBeLessThan(0.2);
    expect(weights?.[TILES - 1]).toBeGreaterThan(0.8);
    const sibling = agreementOf(tileScores(two, one), weights);
    expect(sibling.whole).toBeGreaterThan(0.3);
    expect(sibling.distinct).toBeLessThan(0.2);
    expect(agreementOf(tileScores(one, one), weights).distinct).toBe(1);
  });
});

describe("placements", () => {
  it("finds the same cover at two places among chance matches", () => {
    const next = random(5),
      pairs: Pair[] = [];
    for (const [left, top] of [
      [100, 100],
      [700, 300],
    ] as const)
      for (let n = 0; n < 30; n++) {
        const x = 10 + next() * 140,
          y = 10 + next() * 230;
        pairs.push({
          x,
          y,
          u: left + 2 * x,
          v: top + 2 * y,
          cu: left + 160,
          cv: top + 250,
          error: 20,
        });
      }
    for (let n = 0; n < 60; n++)
      pairs.push({
        x: next() * 160,
        y: next() * 250,
        u: next() * 1280,
        v: next() * 960,
        cu: next() * 1280,
        cv: next() * 960,
        error: 50,
      });
    const found = placements(pairs, { width: 160, height: 250 }, { width: 1280, height: 960 }).sort(
      (a, b) => a.crop.left - b.crop.left,
    );
    expect(found.length).toBe(2);
    expect(found[0]?.crop.left).toBeCloseTo((100 * 100) / 1280, 0);
    expect(found[1]?.crop.left).toBeCloseTo((100 * 700) / 1280, 0);
    expect(found[0]?.inliers).toBeGreaterThanOrEqual(25);
  });
});

describe("locating covers in a photo", () => {
  const covers = library([cover(11), cover(22), paint(blank(160, 250), 33, 0, 250)]);
  const find = (scene: Picture) =>
    locateCards(scenePoints(scene as ImageData), covers, scene as ImageData);
  it("identifies the right card of a series in a darker photo", () => {
    const faces = find(photograph(cover(22), 180, 60));
    expect(faces.map((f) => f.verifiedID)).toEqual(["card-1"]);
  });
  it("does not name a series card that the library does not hold", () => {
    const faces = find(photograph(cover(99), 180, 60));
    expect(faces.some((f) => f.verifiedID)).toBe(false);
  });
});

describe("stored fingerprints", () => {
  it("survive packing and are rejected after a format change", () => {
    const image = cover(11),
      anchors = referencePoints(image as ImageData),
      grid = greyGrid(image);
    const stored = pack("/api/v1/artwork/x/tile1", anchors, grid),
      restored = unpack(stored);
    expect(restored?.anchors.bits).toEqual(anchors.bits);
    expect(restored?.anchors.x[3]).toBeCloseTo(anchors.x[3] ?? 0, 1);
    expect(restored?.anchors.angle[3]).toBeCloseTo(anchors.angle[3] ?? 0, 3);
    expect(restored?.anchors.unit.at(-1)).toBeCloseTo(anchors.unit.at(-1) ?? 0, 1);
    expect(restored?.grid).toEqual(grid);
    expect(unpack({ ...stored, version: FINGERPRINT - 1 })).toBeNull();
  });
});
