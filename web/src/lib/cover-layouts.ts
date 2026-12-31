// Multi-picture layouts and server serialization for cover designs.
import type { BuilderCoverDesign, BuilderCoverPicture } from "./api/types.gen";
import { BACKGROUNDS, CARD, coversCard, heightOf, type Background } from "./cover-design";
import {
  MAX_LAYERS,
  SHAPES,
  WHOLE,
  aspectOf,
  firstLayer,
  fitCrop,
  placeOf,
  shownAspect,
  type CoverSource,
  type Layer,
  type Look,
} from "./cover-layers";

const SAME = 0.004;

export const LAYOUTS = ["tiles", "lead", "words", "pile"] as const;
export type Layout = (typeof LAYOUTS)[number];
interface Slot {
  x: number;
  y: number;
  width: number;
  height: number;
  turn: number;
} // the middle, and sizes, as fractions of the card

const ROWS: Record<number, readonly number[]> = {
  2: [1, 1],
  3: [1, 2],
  4: [2, 2],
  5: [1, 2, 2],
  6: [2, 2, 2],
  7: [1, 2, 2, 2],
  8: [2, 2, 2, 2],
  9: [3, 3, 3],
};
const UNDER_LEAD: Record<number, readonly number[]> = { 3: [2], 4: [3], 5: [4], 7: [3, 3] }; // squares in rows under one large picture
const TILTS = [-9, 6, -4, 9, -7, 4, -3, 7, 0];

function slots(layout: Layout, count: number): Slot[] | undefined {
  const rows = ROWS[count],
    under = UNDER_LEAD[count];
  if (!rows) return undefined;
  switch (layout) {
    case "tiles":
      return rows.flatMap((n, row) =>
        Array.from({ length: n }, (_, i) => ({
          x: (i + 0.5) / n,
          y: (row + 0.5) / rows.length,
          width: 1 / n,
          height: 1 / rows.length,
          turn: 0,
        })),
      );
    case "lead": {
      if (!under) return undefined;
      const lead = 1 - under.reduce((sum, n) => sum + CARD / n, 0);
      let y = lead;
      return [
        { x: 0.5, y: lead / 2, width: 1, height: lead, turn: 0 },
        ...under.flatMap((n) => {
          const high = CARD / n,
            row = Array.from({ length: n }, (_, i) => ({
              x: (i + 0.5) / n,
              y: y + high / 2,
              width: 1 / n,
              height: high,
              turn: 0,
            }));
          y += high;
          return row;
        }),
      ];
    }
    case "words":
      return squares(rows);
    case "pile": {
      const width = count < 4 ? 0.62 : 0.5,
        step = count - 1;
      return Array.from({ length: count }, (_, i) => ({
        x: i % 2 ? 0.64 : 0.36,
        y: 0.24 + (0.52 * i) / step,
        width,
        height: width * CARD,
        turn: TILTS[i] ?? 0,
      }));
    }
  }
}

// squares are squares with gaps between them, under a band left free for words.
function squares(rows: readonly number[]): Slot[] {
  const top = 0.2,
    gap = 0.05,
    most = Math.max(...rows),
    low = 1 - gap * CARD;
  const side = Math.min(
      (1 - gap * (most + 1)) / most,
      ((low - top) / CARD - gap * (rows.length - 1)) / rows.length,
    ),
    high = side * CARD,
    between = gap * CARD;
  const start = top + (low - top - rows.length * high - (rows.length - 1) * between) / 2;
  return rows.flatMap((n, row) =>
    Array.from({ length: n }, (_, i) => ({
      x: 0.5 + (i - (n - 1) / 2) * (side + gap),
      y: start + high / 2 + row * (high + between),
      width: side,
      height: high,
      turn: 0,
    })),
  );
}

/** The layouts there are for this many pictures. */
export const layoutsFor = (count: number): Layout[] =>
  LAYOUTS.filter((layout) => slots(layout, count) !== undefined);

const into = (layer: Layer, slot: Slot): Layer => ({
  ...layer,
  turn: slot.turn,
  place: { x: slot.x, y: slot.y, width: slot.width },
  crop: fitCrop(layer.crop, layer.source.picture.aspect, (slot.width / slot.height) * CARD),
});

/** The pictures arranged, each showing the part that fills its slot. */
export function arrange(layers: readonly Layer[], layout: Layout): readonly Layer[] {
  const places = slots(layout, layers.length);
  return places
    ? layers.map((layer, i) => {
        const slot = places[i];
        return slot ? into(layer, slot) : layer;
      })
    : layers;
}

/** The layout the pictures are in now, if they still are in one. */
export function layoutOf(layers: readonly Layer[]): Layout | undefined {
  const near = (a: number, b: number) => Math.abs(a - b) < SAME;
  return LAYOUTS.find((layout) =>
    slots(layout, layers.length)?.every((slot, i) => {
      const layer = layers[i];
      return (
        layer &&
        layer.turn === slot.turn &&
        near(layer.place.x, slot.x) &&
        near(layer.place.y, slot.y) &&
        near(layer.place.width, slot.width) &&
        near(heightOf(layer.place.width, aspectOf(layer)), slot.height)
      );
    }),
  );
}

/** More pictures on the card: the layout goes on, one picture alone becomes tiles, and any other arrangement gets them in the middle. */
export function withMore(layers: readonly Layer[], more: readonly CoverSource[]): readonly Layer[] {
  const added = more.map(firstLayer),
    all = [...layers, ...added];
  if (all.length === 1) return all;
  const layout = layers.length < 2 ? "tiles" : layoutOf(layers);
  if (layout) return arrange(all, layoutsFor(all.length).includes(layout) ? layout : "tiles");
  return [
    ...layers,
    ...added.map((layer, i) => ({ ...layer, place: { x: 0.5, y: 0.5 + 0.04 * i, width: 0.5 } })),
  ];
}

export function without(layers: readonly Layer[], index: number): readonly Layer[] {
  const layout = layoutOf(layers),
    left = layers.filter((_, i) => i !== index),
    only = left[0];
  if (left.length === 1 && only)
    return [layout ? { ...firstLayer(only.source), flip: only.flip } : only];
  return layout ? arrange(left, layoutsFor(left.length).includes(layout) ? layout : "tiles") : left;
}

/** Another picture in a layer's place; a lone one starts afresh. */
export function replaced(
  layers: readonly Layer[],
  index: number,
  source: CoverSource,
): readonly Layer[] {
  const layer = layers[index];
  if (!layer || layers.length === 1) return [firstLayer(source)];
  return layers.map((l, i) =>
    i === index
      ? {
          ...layer,
          source,
          flip: false,
          crop: fitCrop(WHOLE, source.picture.aspect, aspectOf(layer)),
        }
      : l,
  );
}

/** Two pictures changing places, each filling the other's. */
export function swapped(layers: readonly Layer[], a: number, b: number): readonly Layer[] {
  const one = layers[a],
    two = layers[b];
  if (!one || !two) return layers;
  const put = (from: Layer, to: Layer): Layer => ({
    ...to,
    source: from.source,
    flip: from.flip,
    crop: fitCrop(from.crop, from.source.picture.aspect, aspectOf(to)),
  });
  return layers.map((layer, i) => (i === a ? put(two, one) : i === b ? put(one, two) : layer));
}

/** Whether the pictures leave nothing of the background in sight. */
export function hidesCard(layers: readonly Layer[]): boolean {
  const layout = layers.every((layer) => layer.shape === "none") ? layoutOf(layers) : undefined;
  return (
    layout === "tiles" ||
    layout === "lead" ||
    layers.some(
      (layer) =>
        layer.shape === "none" &&
        layer.turn % 90 === 0 &&
        coversCard(placeOf(layer), shownAspect(layer)),
    )
  );
}

const HEX = /^#[0-9a-f]{6}$/,
  DIGEST = /^[0-9a-f]{64}$/;

function readLook(p: BuilderCoverPicture): Look & { picture: string } {
  const shape = SHAPES.find((name) => name === p.shape),
    crop = { x: p.crop_x, y: p.crop_y, width: p.crop_width, height: p.crop_height };
  if (
    !shape ||
    !DIGEST.test(p.picture) ||
    ![p.x, p.y, p.width, p.turn, ...Object.values(crop)].every(Number.isFinite) ||
    p.width <= 0 ||
    Math.abs(p.turn) > 180 ||
    crop.x < 0 ||
    crop.y < 0 ||
    crop.width <= 0 ||
    crop.height <= 0 ||
    crop.x + crop.width > 1.001 ||
    crop.y + crop.height > 1.001
  )
    throw new Error("invalid_response");
  return {
    picture: p.picture,
    place: { x: p.x, y: p.y, width: p.width },
    turn: p.turn,
    flip: p.flip,
    crop,
    shape,
  };
}

/** A layer as the server keeps it. */
export function writeLayer(layer: Layer, picture: string): BuilderCoverPicture {
  const { crop, place } = layer;
  return {
    picture,
    ...place,
    turn: layer.turn,
    flip: layer.flip,
    crop_x: crop.x,
    crop_y: crop.y,
    crop_width: crop.width,
    crop_height: crop.height,
    shape: layer.shape,
  };
}

/** A design as this server keeps it, checked. */
export function readDesign(design: BuilderCoverDesign): {
  background: Background;
  pictures: (Look & { picture: string })[];
} {
  const kind = BACKGROUNDS.find((name) => name === design.background.kind);
  if (
    design.version !== 1 ||
    !kind ||
    !HEX.test(design.background.colour) ||
    design.pictures.length < 1 ||
    design.pictures.length > MAX_LAYERS
  )
    throw new Error("invalid_response");
  return {
    background: { kind, colour: design.background.colour },
    pictures: design.pictures.map(readLook),
  };
}
