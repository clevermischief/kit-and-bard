// A card cover's design: a picture placed on the card and what fills the card around it.
// Everything here is arithmetic on fractions of the card, so a design can be drawn at any size.

// The size a finished cover is drawn at; the card's shape.
export const COVER_WIDTH = 640,
  COVER_HEIGHT = 1014;
export const CARD = COVER_WIDTH / COVER_HEIGHT;

export const BACKGROUNDS = ["blend", "mirror", "soft", "colour"] as const;
export type BackgroundKind = (typeof BACKGROUNDS)[number];
export interface Background {
  readonly kind: BackgroundKind;
  readonly colour: string;
}

/** A picture's centre and width, as fractions of the card's width (x, width) and height (y). */
export interface Place {
  readonly x: number;
  readonly y: number;
  readonly width: number;
}
export interface Box {
  readonly x: number;
  readonly y: number;
  readonly width: number;
  readonly height: number;
}

// FILL_LOSS is how much of a picture may be cut away to fill the card to begin with; past it
// the whole picture is shown instead, so a square cover keeps its words.
const FILL_LOSS = 0.12;
const SNAP = 0.02,
  LEAST = 0.1,
  MOST = 20,
  SHOWING = 0.1;

const clamp = (value: number, least: number, most: number) =>
  Math.min(most, Math.max(least, value));

/** A picture's height on the card, as a fraction of the card's; aspect is its width over height. */
export const heightOf = (width: number, aspect: number) => (width * CARD) / aspect;

/** Where the picture sits on a card drawn width × height. */
export function boxOf(place: Place, aspect: number, width: number, height: number): Box {
  const w = place.width * width,
    h = heightOf(place.width, aspect) * height;
  return { x: place.x * width - w / 2, y: place.y * height - h / 2, width: w, height: h };
}

/** The width at which the picture just covers the card, and at which all of it just fits. */
export const fillWidth = (aspect: number) => Math.max(1, aspect / CARD);
export const wholeWidth = (aspect: number) => Math.min(1, aspect / CARD);

/** Filling the card when the picture is near its shape, otherwise all of it, in the middle. */
export function firstPlace(aspect: number): Place {
  const whole = wholeWidth(aspect),
    fill = fillWidth(aspect);
  return { x: 0.5, y: 0.5, width: whole / fill >= 1 - FILL_LOSS ? fill : whole };
}

/** The smallest and largest a picture can be made. */
export function widths(aspect: number): { least: number; most: number } {
  const tallest = (MOST * aspect) / CARD;
  return {
    least: Math.max(0.05, Math.min(LEAST, wholeWidth(aspect))),
    most: Math.min(MOST, tallest, Math.max(3, 2 * fillWidth(aspect))),
  };
}

/** The place kept to sizes the editor allows, with part of the picture always on the card. */
export function keepOn(place: Place, aspect: number): Place {
  const { least, most } = widths(aspect),
    width = clamp(place.width, least, most),
    height = heightOf(width, aspect);
  const sides = width / 2 - Math.min(SHOWING, width / 2),
    ends = height / 2 - Math.min(SHOWING, height / 2);
  return { x: clamp(place.x, -sides, 1 + sides), y: clamp(place.y, -ends, 1 + ends), width };
}

export const EDGES = ["top", "middle", "bottom"] as const;
export type Edge = (typeof EDGES)[number];

/** The picture's centre down the card when it touches that edge, or sits in the middle. */
export function edgeY(edge: Edge, place: Place, aspect: number): number {
  const half = heightOf(place.width, aspect) / 2;
  return edge === "top" ? half : edge === "bottom" ? 1 - half : 0.5;
}

export const atEdge = (edge: Edge, place: Place, aspect: number) =>
  Math.abs(place.y - edgeY(edge, place, aspect)) < 0.001;

/** The place pulled onto an edge or the middle when it is nearly there. */
export function snap(place: Place, aspect: number): Place {
  const half = place.width / 2,
    pull = (at: number, to: number[]) => to.find((value) => Math.abs(value - at) < SNAP) ?? at;
  return {
    ...place,
    x: pull(place.x, [0.5, half, 1 - half]),
    y: pull(
      place.y,
      EDGES.map((edge) => edgeY(edge, place, aspect)),
    ),
  };
}

/** The place resized about a point on the card, so what is under a pinch stays there. */
export function resizeAbout(place: Place, width: number, x: number, y: number): Place {
  const k = width / place.width;
  return { x: x + (place.x - x) * k, y: y + (place.y - y) * k, width };
}

/** Whether the picture covers the whole card, leaving nothing to the background. */
export function coversCard(place: Place, aspect: number): boolean {
  const box = boxOf(place, aspect, 1, 1),
    slack = 0.002;
  return (
    box.x <= slack &&
    box.y <= slack &&
    box.x + box.width >= 1 - slack &&
    box.y + box.height >= 1 - slack
  );
}

export const hex = (r: number, g: number, b: number) =>
  "#" +
  [r, g, b]
    .map((v) =>
      Math.round(clamp(v, 0, 255))
        .toString(16)
        .padStart(2, "0"),
    )
    .join("");

/** A few colours that stand out in a picture's pixels (RGBA), most common first and clearly different. */
export function palette(data: Uint8ClampedArray, count = 5): string[] {
  const bins = new Map<number, [number, number, number, number]>();
  for (let i = 0; i + 3 < data.length; i += 4) {
    const r = data[i] ?? 0,
      g = data[i + 1] ?? 0,
      b = data[i + 2] ?? 0;
    if ((data[i + 3] ?? 0) < 128) continue;
    const key = ((r >> 5) << 6) | ((g >> 5) << 3) | (b >> 5),
      bin = bins.get(key) ?? [0, 0, 0, 0];
    bins.set(key, [bin[0] + 1, bin[1] + r, bin[2] + g, bin[3] + b]);
  }
  const chosen: [number, number, number][] = [];
  for (const [n, r, g, b] of [...bins.values()].sort((a, z) => z[0] - a[0])) {
    const colour: [number, number, number] = [r / n, g / n, b / n];
    if (
      chosen.every(
        (other) =>
          Math.hypot(other[0] - colour[0], other[1] - colour[1], other[2] - colour[2]) > 60,
      )
    )
      chosen.push(colour);
    if (chosen.length === count) break;
  }
  return chosen.map((colour) => hex(...colour));
}
