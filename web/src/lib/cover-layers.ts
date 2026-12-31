// The pictures on a cover: each whole picture with the part shown, its turn, flip and
// shape, and the layouts that arrange several. A picture itself is never changed, so every
// one of these can be undone later. Turns are in degrees, clockwise.
import {
  CARD,
  boxOf,
  firstPlace,
  heightOf,
  keepOn,
  snap,
  widths,
  type Place,
} from "./cover-design";
import type { CoverPicture } from "./cover-draw";

export const MAX_LAYERS = 9; // the server's limit
export const SHAPES = ["none", "rounded", "circle", "arch", "heart", "star"] as const;
export type Shape = (typeof SHAPES)[number];
/** The part of a picture that is shown, as fractions of it. */
export interface Crop {
  readonly x: number;
  readonly y: number;
  readonly width: number;
  readonly height: number;
}
/** A picture read for the editor. digest is known once this server keeps it. */
export interface CoverSource {
  readonly picture: CoverPicture;
  readonly blob: Blob;
  digest?: string;
}
/** How a picture is shown. Its place is that of the part shown, before it is turned. */
export interface Look {
  readonly place: Place;
  readonly turn: number;
  readonly flip: boolean;
  readonly crop: Crop;
  readonly shape: Shape;
}
export interface Layer extends Look {
  readonly source: CoverSource;
}

export const WHOLE: Crop = { x: 0, y: 0, width: 1, height: 1 };
const LEAST_CROP = 0.05,
  SAME = 0.004;
const clamp = (value: number, least: number, most: number) =>
  Math.min(most, Math.max(least, value));

/** The shape of the part shown: its width over its height. */
export const cropAspect = (crop: Crop, picture: number) => (picture * crop.width) / crop.height;
export const aspectOf = (layer: Layer) => cropAspect(layer.crop, layer.source.picture.aspect);
export const isWhole = (crop: Crop) => crop.width === 1 && crop.height === 1;

/** A picture as it first goes on an empty card. */
export const firstLayer = (source: CoverSource): Layer => ({
  source,
  place: firstPlace(source.picture.aspect),
  turn: 0,
  flip: false,
  crop: WHOLE,
  shape: "none",
});

/** The largest part of a picture with a shape, about the middle of the part shown now. */
export function fitCrop(crop: Crop, picture: number, wanted: number): Crop {
  const width = Math.min(1, wanted / picture),
    height = Math.min(1, picture / wanted);
  return {
    x: clamp(crop.x + crop.width / 2 - width / 2, 0, 1 - width),
    y: clamp(crop.y + crop.height / 2 - height / 2, 0, 1 - height),
    width,
    height,
  };
}

export const CORNERS_OF_CROP = ["top-left", "top-right", "bottom-left", "bottom-right"] as const;
export type CropCorner = (typeof CORNERS_OF_CROP)[number];

/** The crop with one corner dragged, the opposite one staying. ratio, when given, keeps its width over its height. */
export function dragCorner(
  crop: Crop,
  corner: CropCorner,
  dx: number,
  dy: number,
  ratio?: number,
): Crop {
  const right = corner.endsWith("right"),
    low = corner.startsWith("bottom");
  const x = right ? crop.x : crop.x + crop.width,
    y = low ? crop.y : crop.y + crop.height; // the corner that stays
  const wide = right ? 1 - x : x,
    high = low ? 1 - y : y;
  const grow = right ? dx : -dx,
    deepen = low ? dy : -dy;
  let width = clamp(crop.width + grow, LEAST_CROP, wide),
    height = clamp(crop.height + deepen, LEAST_CROP, high);
  if (ratio) {
    width = Math.abs(grow) >= Math.abs(deepen * ratio) ? width : height * ratio;
    width = clamp(width, Math.max(LEAST_CROP, LEAST_CROP * ratio), Math.min(wide, high * ratio));
    height = width / ratio;
  }
  return { x: right ? x : x - width, y: low ? y : y - height, width, height };
}

export const moveCrop = (crop: Crop, dx: number, dy: number): Crop => ({
  ...crop,
  x: clamp(crop.x + dx, 0, 1 - crop.width),
  y: clamp(crop.y + dy, 0, 1 - crop.height),
});

/** A layer showing another part of its picture: a part of the same shape fills the same place, any other keeps its scale. */
export function recrop(layer: Layer, crop: Crop): Layer {
  const was = aspectOf(layer),
    next = { ...layer, crop };
  if (Math.abs(aspectOf(next) / was - 1) < SAME) return next;
  return settled(
    next,
    { ...layer.place, width: (layer.place.width * crop.width) / layer.crop.width },
    false,
  );
}

/** A layer in another shape. A circle, heart or star starts from a square part of the picture. */
export function reshape(layer: Layer, shape: Shape): Layer {
  const even = shape === "circle" || shape === "heart" || shape === "star",
    next = { ...layer, shape };
  if (!even || Math.abs(aspectOf(layer) - 1) < 0.01) return next;
  const crop = fitCrop(layer.crop, layer.source.picture.aspect, 1);
  return {
    ...next,
    crop,
    place: {
      ...layer.place,
      width: Math.min(layer.place.width, heightOf(layer.place.width, aspectOf(layer)) / CARD),
    },
  };
}

/** A turn kept between -180 and 180. */
export const keepTurn = (turn: number) => {
  const t = ((((turn + 180) % 360) + 360) % 360) - 180;
  return t === -180 ? 180 : t;
};
/** A turn pulled straight when it is nearly there. */
export const snapTurn = (turn: number) => {
  const near = Math.round(turn / 90) * 90;
  return keepTurn(Math.abs(turn - near) < 3 ? near : turn);
};

/** A picture that stands straight, as one that is not turned: its place and shape on the card. */
export function upright(layer: Look, aspect: number): { place: Place; aspect: number } | undefined {
  if (layer.turn % 90 !== 0) return undefined;
  return layer.turn % 180 === 0
    ? { place: layer.place, aspect }
    : { place: { ...layer.place, width: layer.place.width / aspect }, aspect: 1 / aspect };
}

// onSide: the picture lies on its side, so its width is its height on the card.
const onSide = (layer: Look) => layer.turn % 180 !== 0 && layer.turn % 90 === 0;

/** A layer's own place from where it should show, the other way round from placeOf. */
export const fromUpright = (layer: Layer, place: Place): Place =>
  onSide(layer) ? { ...place, width: place.width * aspectOf(layer) } : place;

/** The smallest and largest a layer's own width can be. */
export function ownWidths(layer: Layer): { least: number; most: number } {
  const { least, most } = widths(shownAspect(layer)),
    k = onSide(layer) ? aspectOf(layer) : 1;
  return { least: least * k, most: most * k };
}

/** The layer put somewhere, kept on the card, and settled on an edge or the middle when it is nearly there. */
export function settled(layer: Layer, place: Place, snapping = true): Layer {
  const aspect = aspectOf(layer),
    straight = upright({ ...layer, place }, aspect);
  if (straight)
    return {
      ...layer,
      place: fromUpright(
        layer,
        keepOn(snapping ? snap(straight.place, straight.aspect) : straight.place, straight.aspect),
      ),
    };
  const width = keepOn(place, aspect).width,
    r = Math.max(0, Math.min(width, width / aspect) / 2 - 0.05);
  const pull = (at: number) => (snapping && Math.abs(at - 0.5) < 0.02 ? 0.5 : at);
  return {
    ...layer,
    place: {
      x: clamp(pull(place.x), -r, 1 + r),
      y: clamp(pull(place.y), -r * CARD, 1 + r * CARD),
      width,
    },
  };
}

/** Where a layer shows on the card: its upright place when the picture stands straight, otherwise its own. */
export const placeOf = (layer: Layer): Place =>
  upright(layer, aspectOf(layer))?.place ?? layer.place;
export const shownAspect = (layer: Layer): number =>
  upright(layer, aspectOf(layer))?.aspect ?? aspectOf(layer);

/** The topmost picture under a point of the card, or -1. */
export function layerAt(layers: readonly Layer[], x: number, y: number): number {
  return layers.findLastIndex((layer) => {
    const { place, turn } = layer,
      a = (-turn * Math.PI) / 180,
      dx = x - place.x,
      dy = (y - place.y) / CARD;
    return (
      Math.abs(dx * Math.cos(a) - dy * Math.sin(a)) <= place.width / 2 &&
      Math.abs(dx * Math.sin(a) + dy * Math.cos(a)) <= place.width / aspectOf(layer) / 2
    );
  });
}

/** How far down the card the pictures reach, as fractions of its height. */
export function reach(layers: readonly Layer[]): { top: number; bottom: number } {
  let top = 1,
    bottom = 0;
  for (const layer of layers) {
    const a = (layer.turn * Math.PI) / 180,
      w = layer.place.width,
      half =
        ((Math.abs(w * Math.sin(a)) + Math.abs((w / aspectOf(layer)) * Math.cos(a))) * CARD) / 2;
    top = Math.min(top, layer.place.y - half);
    bottom = Math.max(bottom, layer.place.y + half);
  }
  return { top: clamp(top, 0, 1), bottom: clamp(bottom, 0, 1) };
}

/** A lone picture standing straight, which a background can run on from its edges. */
export const isPlain = (layers: readonly Layer[]) =>
  layers.length === 1 && layers[0]?.shape === "none" && layers[0].turn % 90 === 0;

/** The box of a layer before it is turned, on a card drawn width × height. */
export const layerBox = (layer: Layer, width: number, height: number) =>
  boxOf(layer.place, aspectOf(layer), width, height);

export {
  LAYOUTS,
  arrange,
  hidesCard,
  layoutOf,
  layoutsFor,
  readDesign,
  replaced,
  swapped,
  withMore,
  without,
  writeLayer,
  type Layout,
} from "./cover-layouts";
