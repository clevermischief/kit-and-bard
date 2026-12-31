// Words and series marks on a cover: what they are, where they go and how they are drawn.
// They are kept as words, never drawn into the picture, so they can be changed later.
import "@fontsource-variable/fredoka";
import "@fontsource-variable/lora";
import "@fontsource/bangers";
import "@fontsource/patrick-hand";
import type { BuilderCoverMark, BuilderCoverSeries, BuilderCoverText } from "./api/types.gen";
import type { Box } from "./cover-design";

export const FONTS = ["round", "story", "comic", "hand", "plain"] as const;
export type FontName = (typeof FONTS)[number];
export const EFFECTS = ["none", "shadow", "outline"] as const;
export type Effect = (typeof EFFECTS)[number];
export const MARK_KINDS = ["corner", "ribbon", "spine"] as const;
export type MarkKind = (typeof MARK_KINDS)[number];
export const CORNERS = ["top-left", "top-right", "bottom-left", "bottom-right"] as const;
export type Corner = (typeof CORNERS)[number];

/** Words on the card: their centre, and the letters' size as a fraction of the card's width. */
export interface CoverText {
  readonly text: string;
  readonly x: number;
  readonly y: number;
  readonly size: number;
  readonly font: FontName;
  readonly colour: string;
  readonly effect: Effect;
}
/** Which book of a series the card is. A ribbon uses its corner's half up or down, a spine its half left or right. */
export interface CoverMark {
  readonly kind: MarkKind;
  readonly at: Corner;
  readonly name: string;
  readonly number: string;
  readonly colour: string;
  readonly font: FontName;
}

// The server's limits.
export const MAX_TEXTS = 8,
  MAX_TEXT = 200,
  MAX_SERIES = 80,
  MAX_NUMBER = 6;
const LEAST = 0.03,
  MOST = 0.5;
export const TEXT_SIZES = { least: LEAST, most: MOST };
const LIGHT = "#ffffff",
  DARK = "#000000";
const WIDEST = 0.92,
  LINE = 1.12;
const FACES: Record<FontName, { family: string; weight: number }> = {
  round: { family: "Fredoka Variable", weight: 600 },
  story: { family: "Lora Variable", weight: 700 },
  comic: { family: "Bangers", weight: 400 },
  hand: { family: "Patrick Hand", weight: 400 },
  plain: { family: "Plus Jakarta Sans Variable", weight: 800 },
};

const face = (font: FontName, px: number) =>
  `${FACES[font].weight} ${px}px "${FACES[font].family}", sans-serif`;

/** Loads the letters these words need; a font that cannot be loaded leaves the plain one. */
export async function loadFonts(
  texts: readonly CoverText[],
  mark: CoverMark | undefined,
): Promise<void> {
  const wanted = [
    ...texts.map((t) => [t.font, t.text] as const),
    ...(mark ? [[mark.font, markWords(mark) + mark.number] as const] : []),
  ];
  await Promise.allSettled(
    wanted.map(([font, words]) => document.fonts.load(face(font, 40), words)),
  );
}

// luminance of a "#rrggbb" colour, 0 to 1.
function luminance(colour: string): number {
  const part = (at: number) => {
    const v = parseInt(colour.slice(at, at + 2), 16) / 255;
    return v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4;
  };
  return 0.2126 * part(1) + 0.7152 * part(3) + 0.0722 * part(5);
}

/** White or black, whichever reads better on a colour. */
export const inkOn = (colour: string): string =>
  1.05 / (luminance(colour) + 0.05) >= (luminance(colour) + 0.05) / 0.05 ? LIGHT : DARK;

/** New words, in the larger gap above or below the pictures when there is one, clear of words already there. */
export function newText(
  text: string,
  pictures: { top: number; bottom: number },
  behind: { top: string; bottom: string },
  others: readonly CoverText[],
): CoverText {
  const above = pictures.top,
    below = 1 - pictures.bottom;
  const low = below > above + 0.01 && below > 0.1;
  let y = low ? 1 - below / 2 : above > 0.1 ? above / 2 : 0.12;
  while (others.some((other) => Math.abs(other.y - y) < 0.06) && y < 0.9) y += 0.1;
  const colour = inkOn(low ? behind.bottom : behind.top);
  return {
    text: [...text].slice(0, MAX_TEXT).join(""),
    x: 0.5,
    y: Math.min(0.95, y),
    size: text.length > 24 ? 0.085 : 0.11,
    font: "round",
    colour,
    effect: colour === LIGHT ? "shadow" : "none",
  };
}

/** Words kept on the card and to sizes the editor allows, settling in the middle across it. */
export function keepText(text: CoverText): CoverText {
  const on = (v: number) => Math.min(1, Math.max(0, v));
  return {
    ...text,
    x: Math.abs(text.x - 0.5) < 0.02 ? 0.5 : on(text.x),
    y: on(text.y),
    size: Math.min(MOST, Math.max(LEAST, text.size)),
  };
}

const seriesKey = (name: string) => name.trim().split(/\s+/).join(" ").toLowerCase();

/** The look a series was last given, by its name; spacing and capitals make no difference. */
export function lookFor(
  name: string,
  looks: readonly BuilderCoverSeries[],
): Pick<CoverMark, "kind" | "at" | "colour" | "font"> | undefined {
  const key = seriesKey(name),
    look = key ? looks.find((l) => seriesKey(l.name) === key) : undefined;
  return look ? readLook(look) : undefined;
}

const HEX = /^#[0-9a-f]{6}$/;
const oneOf = <T extends string>(all: readonly T[], value: string): T => {
  const found = all.find((one) => one === value);
  if (!found) throw new Error("invalid_response");
  return found;
};
const colourOf = (value: string) => {
  if (!HEX.test(value)) throw new Error("invalid_response");
  return value;
};
const readLook = (look: { kind: string; at: string; colour: string; font: string }) => ({
  kind: oneOf(MARK_KINDS, look.kind),
  at: oneOf(CORNERS, look.at),
  colour: colourOf(look.colour),
  font: oneOf(FONTS, look.font),
});

/** Words and a mark as this server keeps them, checked. */
export function readText(text: BuilderCoverText): CoverText {
  if (!text.text.trim() || ![text.x, text.y, text.size].every(Number.isFinite) || text.size <= 0)
    throw new Error("invalid_response");
  return {
    text: text.text,
    x: text.x,
    y: text.y,
    size: text.size,
    font: oneOf(FONTS, text.font),
    colour: colourOf(text.colour),
    effect: oneOf(EFFECTS, text.effect),
  };
}
export const readMark = (mark: BuilderCoverMark): CoverMark => ({
  ...readLook(mark),
  name: mark.name,
  number: mark.number,
});

type Measure = (words: string) => number;

/** Words broken into lines no wider than most; a line the parent broke stays broken. */
export function wrap(text: string, most: number, measure: Measure): string[] {
  return text.split("\n").flatMap((paragraph) => {
    const lines: string[] = [];
    for (const word of paragraph.split(/\s+/).filter(Boolean)) {
      const last = lines.at(-1),
        longer = `${last} ${word}`;
      if (last !== undefined && measure(longer) <= most) lines[lines.length - 1] = longer;
      else lines.push(word);
    }
    return lines.length ? lines : [""];
  });
}

interface Layout {
  px: number;
  lines: string[];
  box: Box;
}

// layout fits words to a card drawn `width` across: one long word makes all of them smaller.
function layout(
  g: CanvasRenderingContext2D,
  text: CoverText,
  width: number,
  height: number,
): Layout {
  const most = WIDEST * width;
  let px = text.size * width;
  g.font = face(text.font, px);
  const widest = Math.max(1, ...text.text.split(/\s+/).map((word) => g.measureText(word).width));
  if (widest > most) {
    px *= most / widest;
    g.font = face(text.font, px);
  }
  const lines = wrap(text.text, most + 0.5, (words) => g.measureText(words).width);
  const w = Math.max(...lines.map((line) => g.measureText(line).width)),
    h = lines.length * LINE * px;
  return {
    px,
    lines,
    box: { x: text.x * width - w / 2, y: text.y * height - h / 2, width: w, height: h },
  };
}

/** Where words sit on the card, to pick them up and to show which are chosen. */
export function textBox(g: CanvasRenderingContext2D, text: CoverText): Box {
  g.save();
  const { box } = layout(g, text, g.canvas.width, g.canvas.height);
  g.restore();
  return box;
}

export function drawText(g: CanvasRenderingContext2D, text: CoverText): void {
  g.save();
  const { px, lines, box } = layout(g, text, g.canvas.width, g.canvas.height),
    middle = box.x + box.width / 2;
  g.textAlign = "center";
  g.textBaseline = "middle";
  g.lineJoin = "round";
  g.fillStyle = text.colour;
  const each = (draw: (line: string, y: number) => void) =>
    lines.forEach((line, i) => draw(line, box.y + (i + 0.5) * LINE * px));
  const behind = inkOn(text.colour);
  if (text.effect === "outline") {
    g.strokeStyle = behind;
    g.lineWidth = px * 0.16;
    each((line, y) => g.strokeText(line, middle, y));
  } else if (text.effect === "shadow") {
    g.shadowColor = behind === DARK ? "rgb(0 0 0 / 0.65)" : "rgb(255 255 255 / 0.75)";
    g.shadowBlur = px * 0.18;
    g.shadowOffsetY = px * 0.05;
  }
  each((line, y) => g.fillText(line, middle, y));
  g.restore();
}

/** What a ribbon says: the series, and the number when there is one. */
export const markWords = (mark: CoverMark): string =>
  [mark.name.trim(), mark.number.trim()].filter(Boolean).join(" · ");

export function drawMark(g: CanvasRenderingContext2D, mark: CoverMark): void {
  g.save();
  g.textAlign = "center";
  g.textBaseline = "middle";
  const ink = inkOn(mark.colour),
    number = mark.number.trim();
  if (mark.kind === "corner" && number) corner(g, mark, number, ink);
  if (mark.kind === "ribbon" && markWords(mark)) ribbon(g, mark, ink);
  if (mark.kind === "spine" && markWords(mark)) spine(g, mark, number, ink);
  g.restore();
}

// fitted draws one line about a point, smaller when it would be wider than most.
function fitted(
  g: CanvasRenderingContext2D,
  mark: CoverMark,
  words: string,
  px: number,
  most: number,
): void {
  g.font = face(mark.font, px);
  const wide = g.measureText(words).width;
  if (wide > most) g.font = face(mark.font, (px * most) / wide);
  g.fillText(words, 0, px * 0.04);
}

function corner(g: CanvasRenderingContext2D, mark: CoverMark, number: string, ink: string): void {
  const { width, height } = g.canvas,
    r = 0.125 * width,
    inset = 0.175 * width;
  g.translate(
    mark.at.endsWith("left") ? inset : width - inset,
    mark.at.startsWith("top") ? inset : height - inset,
  );
  g.shadowColor = "rgb(0 0 0 / 0.35)";
  g.shadowBlur = r * 0.25;
  g.fillStyle = mark.colour;
  g.beginPath();
  g.arc(0, 0, r, 0, 2 * Math.PI);
  g.fill();
  g.shadowColor = "transparent";
  g.strokeStyle = ink;
  g.lineWidth = r * 0.06;
  g.beginPath();
  g.arc(0, 0, r * 0.86, 0, 2 * Math.PI);
  g.stroke();
  g.fillStyle = ink;
  fitted(g, mark, number, r * 1.15, r * 1.35);
}

function ribbon(g: CanvasRenderingContext2D, mark: CoverMark, ink: string): void {
  const { width, height } = g.canvas,
    deep = 0.13 * width,
    inset = 0.05 * width;
  g.translate(width / 2, mark.at.startsWith("top") ? inset + deep / 2 : height - inset - deep / 2);
  g.fillStyle = mark.colour;
  g.fillRect(-width / 2, -deep / 2, width, deep);
  g.fillStyle = ink;
  fitted(g, mark, markWords(mark), deep * 0.56, width * 0.9);
}

function spine(g: CanvasRenderingContext2D, mark: CoverMark, number: string, ink: string): void {
  const { width, height } = g.canvas,
    wide = 0.13 * width,
    left = mark.at.endsWith("left");
  g.translate(left ? wide / 2 : width - wide / 2, 0);
  g.fillStyle = mark.colour;
  g.fillRect(-wide / 2, 0, wide, height);
  g.fillStyle = ink;
  if (number) {
    g.save();
    g.translate(0, wide * 0.75);
    fitted(g, mark, number, wide * 0.72, wide * 0.82);
    g.restore();
  }
  g.translate(0, number ? height / 2 + wide / 2 : height / 2);
  g.rotate(-Math.PI / 2);
  fitted(g, mark, mark.name.trim(), wide * 0.56, height - wide * (number ? 2.6 : 1));
}
