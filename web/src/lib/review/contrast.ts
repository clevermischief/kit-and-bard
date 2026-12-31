// Text colours of the review pictures, worked out from what is behind the words.
// A picture looks the same in every theme of the app, so its palette is fixed here and is not
// read from tokens.css. The values are the two brand colours and their neighbours.
export type Colour = readonly [number, number, number];

export const CREAM: Colour = [250, 247, 242],
  INK: Colour = [31, 35, 40],
  NIGHT: Colour = [15, 52, 49],
  TEAL: Colour = [22, 66, 63],
  SEA: Colour = [29, 92, 86],
  DEEP: Colour = [11, 41, 39];
export const AMBER: Colour = [224, 168, 74],
  AMBER_LIGHT: Colour = [245, 208, 128];
const BARD: Colour = [183, 121, 31],
  BARD_WORDS: Colour = [156, 96, 12],
  BARD_DEEP: Colour = [122, 74, 8];
const KIT: Colour = [47, 127, 120],
  KIT_DEEP: Colour = [27, 79, 74],
  KIT_SOFT: Colour = [95, 184, 174];

/** Plain covers for cards whose own cover is not drawn. */
export const KIT_TILES: readonly Colour[] = [KIT, SEA, KIT_DEEP, BARD_DEEP];

/** WCAG AA: small words, and large words or marks. */
export const SMALL = 4.5,
  LARGE = 3;
export const WASH_MIN = 0.55,
  WASH_MAX = 0.95;

const linear = (c: number) => {
  const v = c / 255;
  return v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4;
};
export const luminance = (c: Colour) =>
  0.2126 * linear(c[0]) + 0.7152 * linear(c[1]) + 0.0722 * linear(c[2]);
export function ratio(a: Colour, b: Colour): number {
  const x = luminance(a),
    y = luminance(b);
  return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05);
}
/** One colour laid over another at a strength. */
export function over(top: Colour, alpha: number, under: Colour): Colour {
  const mix = (i: 0 | 1 | 2) => top[i] * alpha + under[i] * (1 - alpha);
  return [mix(0), mix(1), mix(2)];
}
export const css = (c: Colour, alpha = 1) =>
  `rgb(${c.map((v) => Math.round(v)).join(" ")} / ${alpha})`;

export interface Theme {
  ground: Colour;
  dark: boolean;
  words: Colour;
  accent: Colour;
  accentLarge: Colour;
  kit: Colour;
  mark: Colour;
  rule: string;
  box: string;
}

const firstPassing = (colours: readonly Colour[], ground: Colour, least: number, last: Colour) =>
  colours.find((c) => ratio(c, ground) >= least) ?? last;

/** Cream or ink, whichever reads better, and the first brand colour that passes. */
export function themeFor(ground: Colour): Theme {
  const dark = ratio(CREAM, ground) >= ratio(INK, ground),
    words = dark ? CREAM : INK;
  const accents = dark ? [AMBER, AMBER_LIGHT] : [BARD, BARD_WORDS, BARD_DEEP];
  return {
    ground,
    dark,
    words,
    accent: firstPassing(accents, ground, SMALL, words),
    accentLarge: firstPassing(accents, ground, LARGE, words),
    kit: dark ? words : firstPassing([KIT, KIT_DEEP], ground, SMALL, words),
    mark: firstPassing(dark ? [KIT_SOFT] : [KIT, KIT_DEEP], ground, LARGE, words),
    rule: css(words, dark ? 0.22 : 0.18),
    box: dark ? css([8, 30, 28], 0.5) : css([255, 255, 255], 0.75),
  };
}

/** The weakest night wash over this colour that lets cream words and the amber accent pass. */
export function washFor(lightest: Colour): number {
  for (let percent = WASH_MIN * 100; percent < WASH_MAX * 100; percent++) {
    const ground = over(NIGHT, percent / 100, lightest);
    if (ratio(CREAM, ground) >= SMALL && ratio(AMBER, ground) >= SMALL) return percent / 100;
  }
  return WASH_MAX;
}

/** The lightest block of a picture's pixels. Blocks, not single pixels: one white speck does
 * not decide the wash, while anything as big as a letter does. */
export function lightestBlock(
  pixels: Uint8ClampedArray,
  width: number,
  height: number,
  block = 6,
): Colour {
  let best: Colour = [0, 0, 0],
    light = -1;
  for (let top = 0; top < height; top += block) {
    for (let left = 0; left < width; left += block) {
      const average = blockAverage(pixels, width, [
        left,
        top,
        Math.min(width, left + block),
        Math.min(height, top + block),
      ]);
      const value = luminance(average);
      if (value > light) {
        light = value;
        best = average;
      }
    }
  }
  return best;
}

function blockAverage(
  pixels: Uint8ClampedArray,
  width: number,
  [left, top, right, bottom]: readonly [number, number, number, number],
): Colour {
  let r = 0,
    g = 0,
    b = 0;
  for (let y = top; y < bottom; y++) {
    for (let x = left; x < right; x++) {
      const i = (y * width + x) * 4;
      r += pixels[i] ?? 0;
      g += pixels[i + 1] ?? 0;
      b += pixels[i + 2] ?? 0;
    }
  }
  const n = Math.max(1, (right - left) * (bottom - top));
  return [r / n, g / n, b / n];
}
