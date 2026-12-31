// Drawing helpers for the review pictures. Every picture is laid out on a board 360
// units wide; the canvas scales it, so the app, a thumbnail and a 1080 px file are one drawing.
import {
  AMBER,
  css,
  KIT_TILES,
  LARGE,
  NIGHT,
  ratio,
  SMALL,
  themeFor,
  type Colour,
  type Theme,
} from "./contrast";

export type Shape = "story" | "post" | "square";
export const WIDTH = 360;
export const HEIGHTS: Record<Shape, number> = { story: 640, post: 450, square: 360 };
/** Space a picture keeps clear: a Story's app covers its top and bottom with buttons. */
const TOP: Record<Shape, number> = { story: 96, post: 20, square: 16 },
  BOTTOM: Record<Shape, number> = { story: 92, post: 18, square: 12 };
export const LEFT = 22,
  INNER = WIDTH - 2 * LEFT,
  COVER = 1.58;

export type Picture = HTMLImageElement | ImageBitmap | HTMLCanvasElement | OffscreenCanvas;
/** A card as the pictures show it; image is null when its cover may not or cannot be drawn,
 * and withheld when its title is replaced because the card is the family's own. */
export interface Look {
  id: string;
  title: string;
  image: Picture | null;
  withheld?: boolean;
}
export interface Word {
  text: string;
  ratio: number;
  least: number;
  base: number;
}
type Ink = "words" | "accent" | "accentLarge" | "kit";
export interface Style {
  size: number;
  weight?: number;
  body?: boolean;
  ink?: Ink;
  align?: "left" | "center" | "right";
  width?: number;
  lines?: number;
  leading?: number;
  spacing?: number;
  /** The colour behind these words when it is not the picture's own ground. */
  on?: Colour;
}

const fontOf = (style: Style, size: number) =>
  `${style.weight ?? 800} ${size}px ${style.body ? '"Inter Variable"' : '"Plus Jakarta Sans Variable"'}, system-ui, sans-serif`;
/** WCAG counts bold from 18.66 px as large. A 1080 px picture is seen about 360 wide, so units are px. */
const isLarge = (style: Style, size: number) =>
  size >= 24 || (size >= 18.66 && (style.weight ?? 800) >= 700);

export class Pen {
  readonly words: Word[] = [];
  readonly height: number;
  readonly top: number;
  readonly bottom: number;
  theme: Theme;

  constructor(
    readonly ctx: CanvasRenderingContext2D,
    readonly shape: Shape,
    ground: Colour,
  ) {
    this.height = HEIGHTS[shape];
    this.top = TOP[shape];
    this.bottom = this.height - BOTTOM[shape];
    this.theme = themeFor(ground);
  }

  get tight(): boolean {
    return this.shape === "square";
  }

  fill(ground: Colour): void {
    this.theme = themeFor(ground);
    this.ctx.fillStyle = css(ground);
    this.ctx.fillRect(0, 0, WIDTH, this.height);
  }

  private use(style: Style, size: number): void {
    this.ctx.font = fontOf(style, size);
    // Safari before 18 has no letter spacing; the words are then set a little wider or tighter.
    if ("letterSpacing" in this.ctx) this.ctx.letterSpacing = `${(style.spacing ?? 0) * size}px`;
  }

  measure(text: string, style: Style): number {
    this.use(style, style.size);
    return this.ctx.measureText(text).width;
  }

  /** Words from the top of their first line. Too many of them shrink by up to a third, then end in "…". Returns the bottom. */
  text(value: string, x: number, y: number, style: Style): number {
    const { size, rows } = this.fit(value, style);
    const line = size * (style.leading ?? 1.2);
    const ground = style.on ?? this.theme.ground,
      theme = style.on ? themeFor(style.on) : this.theme;
    const large = isLarge(style, size),
      ink = style.ink ?? "words",
      colour = theme[ink === "accentLarge" && !large ? "accent" : ink];
    this.ctx.fillStyle = css(colour);
    this.ctx.textAlign = style.align ?? "left";
    this.ctx.textBaseline = "alphabetic";
    const base = y + (line - size) / 2 + size * 0.8;
    rows.forEach((row, i) => this.ctx.fillText(row, x, base + i * line));
    this.words.push({
      text: rows.join(" "),
      base,
      ratio: ratio(colour, ground),
      least: large ? LARGE : SMALL,
    });
    return y + rows.length * line;
  }

  private fit(value: string, style: Style): { size: number; rows: string[] } {
    const width = style.width ?? INNER,
      lines = style.lines ?? 1;
    let size = style.size,
      rows: string[] = [];
    for (const part of [1, 0.92, 0.84, 0.76, 0.68]) {
      size = style.size * part;
      this.use(style, size);
      rows = this.wrap(value, width);
      if (rows.length <= lines && rows.every((row) => this.ctx.measureText(row).width <= width))
        return { size, rows };
    }
    const kept = rows.slice(0, lines),
      last = rows.length > lines ? rows.slice(lines - 1).join(" ") : (kept.at(-1) ?? "");
    return {
      size,
      rows: [
        ...kept.slice(0, -1).map((row) => this.cut(row, width, false)),
        this.cut(last, width, rows.length > lines),
      ],
    };
  }

  private wrap(value: string, width: number): string[] {
    const rows: string[] = [];
    for (const word of value.split(/[ \n\t]+/).filter(Boolean)) {
      const joined = rows.length ? `${rows.at(-1)} ${word}` : word;
      if (rows.length && this.ctx.measureText(joined).width <= width)
        rows[rows.length - 1] = joined;
      else rows.push(word);
    }
    return rows.length ? rows : [""];
  }

  private cut(value: string, width: number, more: boolean): string {
    if (!more && this.ctx.measureText(value).width <= width) return value;
    const letters = [...value];
    while (
      letters.length > 1 &&
      this.ctx.measureText(`${letters.join("").trimEnd()}…`).width > width
    )
      letters.pop();
    return `${letters.join("").trimEnd()}…`;
  }

  box(
    x: number,
    y: number,
    width: number,
    height: number,
    style: { radius: number; fill?: string; stroke?: string },
  ): void {
    const { fill, stroke } = style;
    this.path(x, y, width, height, style.radius);
    if (fill) {
      this.ctx.fillStyle = fill;
      this.ctx.fill();
    }
    if (stroke) {
      this.ctx.strokeStyle = stroke;
      this.ctx.lineWidth = 1;
      this.ctx.stroke();
    }
  }

  private path(x: number, y: number, width: number, height: number, radius: number): void {
    const r = Math.max(0, Math.min(radius, width / 2, height / 2)),
      c = this.ctx;
    c.beginPath();
    c.moveTo(x + r, y);
    c.arcTo(x + width, y, x + width, y + height, r);
    c.arcTo(x + width, y + height, x, y + height, r);
    c.arcTo(x, y + height, x, y, r);
    c.arcTo(x, y, x + width, y, r);
    c.closePath();
  }

  line(y: number): void {
    this.ctx.fillStyle = this.theme.rule;
    this.ctx.fillRect(LEFT, y, INNER, 1);
  }

  /** A cover filling a card's shape; a card without one gets a plain brand tile with the raccoon. */
  cover(
    look: Look,
    icon: Picture | null,
    at: { x: number; y: number; width: number; radius?: number; shadow?: boolean },
  ): void {
    const { x, y, width } = at,
      height = width * COVER,
      c = this.ctx,
      radius = at.radius ?? Math.max(3, width * 0.07);
    if (at.shadow) {
      c.save();
      c.shadowColor = css([0, 0, 0], 0.4);
      c.shadowBlur = c.getTransform().a * 14;
      c.shadowOffsetY = c.getTransform().a * 6;
      this.box(x, y, width, height, { radius: radius, fill: css(NIGHT) });
      c.restore();
    }
    c.save();
    this.path(x, y, width, height, radius);
    c.clip();
    if (look.image) fillWith(c, look.image, x, y, width, height);
    else {
      c.fillStyle = css(
        KIT_TILES[
          [...look.id].reduce((sum, letter) => sum + letter.charCodeAt(0), 0) % KIT_TILES.length
        ] ?? NIGHT,
      );
      c.fillRect(x, y, width, height);
      if (icon)
        c.drawImage(
          icon,
          x + width * 0.25,
          y + height / 2 - width * 0.25,
          width * 0.5,
          width * 0.5,
        );
    }
    c.restore();
  }

  /** A round mark on a cover's corner: a tick, a rank, or how many times. */
  badge(text: string, x: number, y: number, size: number, ground: Colour = AMBER): void {
    this.ctx.beginPath();
    this.ctx.arc(x, y, size / 2, 0, Math.PI * 2);
    this.ctx.fillStyle = css(ground);
    this.ctx.fill();
    const height = size * 0.56;
    this.text(text, x, y - height * 0.6, {
      size: height,
      align: "center",
      width: size,
      on: ground,
    });
  }
}

function measureOf(image: Picture): { width: number; height: number } {
  return "naturalWidth" in image
    ? { width: image.naturalWidth, height: image.naturalHeight }
    : image;
}

function fillWith(
  c: CanvasRenderingContext2D,
  image: Picture,
  ...[x, y, width, height]: [number, number, number, number]
): void {
  const size = measureOf(image);
  if (!size.width || !size.height) return;
  const scale = Math.max(width / size.width, height / size.height),
    w = width / scale,
    h = height / scale;
  c.drawImage(image, (size.width - w) / 2, (size.height - h) / 2, w, h, x, y, width, height);
}

/** What a picture says, for a screen reader: words on one line stay together. */
export function spoken(words: readonly Word[]): string {
  return words.reduce((said, word, i) => {
    if (!word.text) return said;
    const before = words[i - 1];
    return !said
      ? word.text
      : said + (before && Math.abs(before.base - word.base) < 4 ? " " : ". ") + word.text;
  }, "");
}
