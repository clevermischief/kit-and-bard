// Drawing a cover design on a canvas, at any size: the editor's preview and the finished
// cover are the same drawing. Plain Canvas 2D; nothing is sent anywhere.
import {
  boxOf,
  coversCard,
  hex,
  palette,
  type Background,
  type BackgroundKind,
  type Box,
  type Place,
} from "./cover-design";
import { isPlain, isWhole, layerBox, placeOf, type Layer } from "./cover-layers";
import { clipTo } from "./cover-shapes";
import { drawMark, drawText, type CoverMark, type CoverText } from "./cover-words";

// BACKING is under everything: a JPEG has no transparency. It is image data for the card, not a
// colour of this interface, so it is not a design token.
export const BACKING = "#ffffff";
// PLAIN is offered as a background beside a picture's own colours.
export const PLAIN: readonly string[] = [BACKING, "#000000"];
const FADE = 0.07; // how far the picture fades into its own edge colours, over the card's width
const MIRROR_FADE = 0.2; // how soon a reflection goes soft
const SOFTER = [4, 16, 32, 16, 4],
  SOFTEST = [4, 16, 64, 128, 64, 16, 4];

interface Gaps {
  left: boolean;
  right: boolean;
  top: boolean;
  bottom: boolean;
}
interface Edges {
  left: string;
  right: string;
  top: string;
  bottom: string;
}

export function newSheet(
  width: number,
  height: number,
): [HTMLCanvasElement, CanvasRenderingContext2D] {
  const canvas = document.createElement("canvas");
  canvas.width = Math.max(1, Math.round(width));
  canvas.height = Math.max(1, Math.round(height));
  const g = canvas.getContext("2d");
  if (!g) throw new Error("no_canvas");
  g.imageSmoothingQuality = "high";
  return [canvas, g];
}

/** A picture ready to draw on covers, with what its backgrounds need worked out once. */
export class CoverPicture {
  readonly aspect: number;
  #edges: Edges | undefined;
  #colours: string[] | undefined;

  constructor(readonly image: HTMLCanvasElement) {
    this.aspect = image.width / image.height;
  }

  /** The average colour along each side. */
  get edges(): Edges {
    const { width: w, height: h } = this.image,
      deep = Math.max(1, Math.round(Math.min(w, h) / 50));
    this.#edges ??= {
      left: this.#average(0, 0, deep, h),
      right: this.#average(w - deep, 0, deep, h),
      top: this.#average(0, 0, w, deep),
      bottom: this.#average(0, h - deep, w, deep),
    };
    return this.#edges;
  }

  /** Colours to offer for a plain background. */
  get colours(): string[] {
    this.#colours ??= palette(this.#pixels(0, 0, this.image.width, this.image.height, 48));
    return this.#colours;
  }

  #average(x: number, y: number, w: number, h: number): string {
    const data = this.#pixels(x, y, w, h, 24);
    let r = 0,
      g = 0,
      b = 0,
      n = 0;
    for (let i = 0; i + 3 < data.length; i += 4) {
      const a = (data[i + 3] ?? 0) / 255;
      r += (data[i] ?? 0) * a;
      g += (data[i + 1] ?? 0) * a;
      b += (data[i + 2] ?? 0) * a;
      n += a;
    }
    return n > 0.5 ? hex(r / n, g / n, b / n) : BACKING;
  }

  #pixels(x: number, y: number, w: number, h: number, side: number): Uint8ClampedArray {
    const [canvas, g] = newSheet(Math.min(side, w), Math.min(side, h));
    g.drawImage(this.image, x, y, w, h, 0, 0, canvas.width, canvas.height);
    return g.getImageData(0, 0, canvas.width, canvas.height).data;
  }
}

const views = new WeakMap<CoverPicture, Map<string, CoverPicture>>();

/** The part of a picture a layer shows, flipped, and turned when it stands straight on its side. Worked out once for each look. */
export function viewOf(layer: Layer): CoverPicture {
  const {
      source: { picture },
      crop,
      flip,
    } = layer,
    turn = layer.turn % 90 === 0 && layer.shape === "none" ? layer.turn : 0;
  if (isWhole(crop) && !flip && turn === 0) return picture;
  const known = views.get(picture) ?? new Map<string, CoverPicture>(),
    key = [crop.x, crop.y, crop.width, crop.height, flip, turn].join();
  let view = known.get(key);
  if (!view) {
    const { image } = picture,
      w = Math.max(1, crop.width * image.width),
      h = Math.max(1, crop.height * image.height),
      sideways = turn % 180 !== 0;
    const [canvas, g] = newSheet(sideways ? h : w, sideways ? w : h);
    g.translate(canvas.width / 2, canvas.height / 2);
    g.rotate((turn * Math.PI) / 180);
    g.scale(flip ? -1 : 1, 1);
    g.drawImage(image, crop.x * image.width, crop.y * image.height, w, h, -w / 2, -h / 2, w, h);
    view = new CoverPicture(canvas);
    if (known.size >= 4) known.clear(); // an undo or two back; the rest is worked out again
    known.set(key, view);
    views.set(picture, known);
  }
  return view;
}

/** The colours to offer from a cover's pictures. */
export const coloursOf = (layers: readonly Layer[]): string[] =>
  [
    ...new Set(
      layers.flatMap((layer) =>
        viewOf(layer).colours.slice(0, layers.length > 2 ? 2 : layers.length > 1 ? 3 : 5),
      ),
    ),
  ].slice(0, 8);

/** The background really drawn: a reflection needs one picture standing straight. */
export const backgroundFor = (layers: readonly Layer[], kind: BackgroundKind): BackgroundKind =>
  kind === "mirror" && !isPlain(layers) ? "soft" : kind;

/** The colours behind the top and bottom of the card, for words to be read on. */
export function behindWords(
  layers: readonly Layer[],
  background: Background,
): { top: string; bottom: string } {
  const first = layers[0],
    last = layers.at(-1);
  if (background.kind === "colour" || !first || !last)
    return { top: background.colour, bottom: background.colour };
  return { top: viewOf(first).edges.top, bottom: viewOf(last).edges.bottom };
}

/** Draws everything on a cover: the background, the pictures, the series mark, then the words. */
export function drawDesign(
  g: CanvasRenderingContext2D,
  design: {
    layers: readonly Layer[];
    background: Background;
    mark: CoverMark | undefined;
    texts: readonly CoverText[];
  },
): void {
  const { layers, background } = design,
    first = layers[0];
  if (first && isPlain(layers)) drawCover(g, viewOf(first), placeOf(first), background);
  else if (first) {
    drawBehind(g, layers, background);
    for (const layer of layers) drawLayer(g, layer);
  }
  if (design.mark) drawMark(g, design.mark);
  for (const text of design.texts) drawText(g, text);
}

// drawBehind fills the whole card for pictures that do not simply run on into it.
function drawBehind(
  g: CanvasRenderingContext2D,
  layers: readonly Layer[],
  background: Background,
): void {
  const { width, height } = g.canvas,
    kind = backgroundFor(layers, background.kind),
    first = layers[0];
  g.imageSmoothingQuality = "high";
  g.fillStyle = background.colour;
  if (kind === "blend") {
    const { top, bottom } = behindWords(layers, background),
      fill = g.createLinearGradient(0, 0, 0, height);
    fill.addColorStop(0.1, top);
    fill.addColorStop(0.9, bottom);
    g.fillStyle = fill;
  }
  g.fillRect(0, 0, width, height);
  if (kind === "soft" && first)
    put(g, softCopy(viewOf(first), width, height), { x: 0, y: 0, width, height });
}

function drawLayer(g: CanvasRenderingContext2D, layer: Layer): void {
  const { width, height } = g.canvas,
    view = viewOf(layer);
  if (layer.shape === "none" && layer.turn % 90 === 0) {
    // Whole pixels, so tiles meet without a line between them.
    const box = boxOf(placeOf(layer), view.aspect, width, height),
      x = Math.round(box.x),
      y = Math.round(box.y);
    put(g, view.image, {
      x,
      y,
      width: Math.round(box.x + box.width) - x,
      height: Math.round(box.y + box.height) - y,
    });
    return;
  }
  const box = layerBox(layer, width, height);
  g.save();
  g.translate(box.x + box.width / 2, box.y + box.height / 2);
  g.rotate((layer.turn * Math.PI) / 180);
  clipTo(g, layer.shape, box.width, box.height);
  put(g, view.image, {
    x: -box.width / 2,
    y: -box.height / 2,
    width: box.width,
    height: box.height,
  });
  g.restore();
}

/** Draws the picture and its background over the whole of a canvas. */
function drawCover(
  g: CanvasRenderingContext2D,
  picture: CoverPicture,
  place: Place,
  background: Background,
): void {
  const { width, height } = g.canvas,
    box = boxOf(place, picture.aspect, width, height);
  g.imageSmoothingQuality = "high";
  g.fillStyle = BACKING;
  g.fillRect(0, 0, width, height);
  if (coversCard(place, picture.aspect)) {
    put(g, picture.image, box);
    return;
  }
  const gaps = {
    left: box.x > 0.5,
    top: box.y > 0.5,
    right: box.x + box.width < width - 0.5,
    bottom: box.y + box.height < height - 0.5,
  };
  switch (background.kind) {
    case "colour":
      g.fillStyle = background.colour;
      g.fillRect(0, 0, width, height);
      put(g, picture.image, box);
      break;
    case "soft":
      put(g, softCopy(picture, width, height), { x: 0, y: 0, width, height });
      put(g, picture.image, box);
      break;
    case "mirror":
      mirror(g, picture, box, gaps);
      break;
    case "blend":
      blend(g, picture, box, gaps);
      break;
  }
}

function put(g: CanvasRenderingContext2D, image: CanvasImageSource, box: Box): void {
  g.drawImage(image, box.x, box.y, box.width, box.height);
}

const within = (value: number) => Math.min(1, Math.max(0, value));

// blend runs the picture's top and bottom colours up and down the card, or its side colours
// across when the gaps are only there, and fades the picture's open sides into them.
function blend(g: CanvasRenderingContext2D, picture: CoverPicture, box: Box, gaps: Gaps): void {
  const { width, height } = g.canvas,
    across = !gaps.top && !gaps.bottom,
    edges = picture.edges;
  const fill = across
    ? g.createLinearGradient(0, 0, width, 0)
    : g.createLinearGradient(0, 0, 0, height);
  const from = across ? box.x / width : box.y / height,
    size = across ? box.width / width : box.height / height;
  fill.addColorStop(within(from), across ? edges.left : edges.top);
  fill.addColorStop(within(from + size), across ? edges.right : edges.bottom);
  g.fillStyle = fill;
  g.fillRect(0, 0, width, height);
  const [sheet, s] = newSheet(width, height);
  put(s, picture.image, box);
  fadeSides(s, box, gaps, Math.min(FADE * width, box.width / 4, box.height / 4));
  g.drawImage(sheet, 0, 0);
}

// fadeSides makes what is drawn see-through towards each open side of the box.
function fadeSides(g: CanvasRenderingContext2D, box: Box, gaps: Gaps, deep: number): void {
  const { width, height } = g.canvas,
    right = box.x + box.width,
    bottom = box.y + box.height;
  const sides: [boolean, number, number, number, number][] = [
    [gaps.left, box.x, 0, box.x + deep, 0],
    [gaps.right, right, 0, right - deep, 0],
    [gaps.top, 0, box.y, 0, box.y + deep],
    [gaps.bottom, 0, bottom, 0, bottom - deep],
  ];
  g.globalCompositeOperation = "destination-in";
  for (const [open, x0, y0, x1, y1] of sides) {
    if (!open) continue;
    const fade = g.createLinearGradient(x0, y0, x1, y1);
    for (const t of [0, 0.25, 0.5, 0.75, 1])
      fade.addColorStop(t, `rgb(0 0 0 / ${t * t * (3 - 2 * t)})`); // eased, so neither end shows a line
    g.fillStyle = fade;
    g.fillRect(0, 0, width, height);
  }
  g.globalCompositeOperation = "source-over";
}

// tiles counts the reflections needed before and after a picture to reach both sides.
const tiles = (at: number, size: number, length: number) => ({
  first: Math.min(0, -Math.ceil(at / size)),
  last: Math.max(0, Math.ceil((length - at - size) / size)),
});

// mirror reflects the picture past its edges as often as it takes, softer further away.
function mirror(g: CanvasRenderingContext2D, picture: CoverPicture, box: Box, gaps: Gaps): void {
  const { width, height } = g.canvas,
    [sheet, s] = newSheet(width, height);
  const across = tiles(box.x, box.width, width),
    down = tiles(box.y, box.height, height);
  for (let i = across.first; i <= across.last; i++) {
    for (let j = down.first; j <= down.last; j++) {
      s.save();
      s.translate(box.x + (i + 0.5) * box.width, box.y + (j + 0.5) * box.height);
      s.scale(i % 2 ? -1 : 1, j % 2 ? -1 : 1);
      put(s, picture.image, {
        x: -box.width / 2,
        y: -box.height / 2,
        width: box.width,
        height: box.height,
      });
      s.restore();
    }
  }
  g.drawImage(sheet, 0, 0);
  const soft = soften(sheet, SOFTER);
  if (gaps.top || gaps.bottom) g.drawImage(awayFrom(soft, g.canvas, box, false), 0, 0);
  if (gaps.left || gaps.right) g.drawImage(awayFrom(soft, g.canvas, box, true), 0, 0);
  put(g, picture.image, box);
}

// awayFrom keeps a layer only away from the picture, coming in over MIRROR_FADE.
function awayFrom(
  layer: HTMLCanvasElement,
  card: { width: number; height: number },
  box: Box,
  across: boolean,
): HTMLCanvasElement {
  const { width, height } = card,
    [sheet, s] = newSheet(width, height);
  const start = across ? box.x : box.y,
    end = start + (across ? box.width : box.height),
    deep = MIRROR_FADE * width,
    length = across ? width : height;
  s.drawImage(layer, 0, 0, width, height);
  const fade = across
    ? s.createLinearGradient(-deep, 0, length + deep, 0)
    : s.createLinearGradient(0, -deep, 0, length + deep);
  const stop = (at: number, alpha: number) =>
    fade.addColorStop(within((at + deep) / (length + 2 * deep)), `rgb(0 0 0 / ${alpha})`);
  stop(start - deep, 1);
  stop(start, 0);
  stop(end, 0);
  stop(end + deep, 1);
  s.globalCompositeOperation = "destination-in";
  s.fillStyle = fade;
  s.fillRect(0, 0, width, height);
  return sheet;
}

// softCopy is the picture filling the card, far out of focus.
function softCopy(picture: CoverPicture, width: number, height: number): HTMLCanvasElement {
  const [sheet, s] = newSheet(width, height),
    full = Math.max(width, height * picture.aspect);
  put(s, picture.image, {
    x: (width - full) / 2,
    y: (height - full / picture.aspect) / 2,
    width: full,
    height: full / picture.aspect,
  });
  return soften(sheet, SOFTEST);
}

// soften shrinks and grows a drawing in steps: Safari has no canvas blur. The steps are parts of
// 640 pixels across, so a small preview looks as the finished cover will.
function soften(from: HTMLCanvasElement, steps: readonly number[]): HTMLCanvasElement {
  let soft = from;
  for (const part of steps) {
    const [next, n] = newSheet(640 / part, ((640 / part) * from.height) / from.width);
    n.drawImage(soft, 0, 0, next.width, next.height);
    soft = next;
  }
  return soft;
}
