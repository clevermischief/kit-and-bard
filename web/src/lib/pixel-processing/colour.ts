// Perceptual palette comparisons. Oklab equations: https://bottosson.github.io/posts/oklab/
export type Lab = readonly [number, number, number];

/** Image content colours, separate from the semantic interface colours. */
export function colourCSS(colour: readonly number[]): string {
  return `rgb(${colour.join(" ")})`;
}

export function channel(data: Uint8ClampedArray | readonly number[], index: number): number {
  return data[index] ?? 0;
}

export function pixelLab(data: Uint8ClampedArray, index: number): Lab {
  return lab(channel(data, index), channel(data, index + 1), channel(data, index + 2));
}

function linear(value: number): number {
  const n = value / 255;
  return n <= 0.04045 ? n / 12.92 : ((n + 0.055) / 1.055) ** 2.4;
}

export function lab(r: number, g: number, b: number): Lab {
  const red = linear(r),
    green = linear(g),
    blue = linear(b);
  const l = Math.cbrt(0.4122214708 * red + 0.5363325363 * green + 0.0514459929 * blue);
  const m = Math.cbrt(0.2119034982 * red + 0.6806995451 * green + 0.1073969566 * blue);
  const s = Math.cbrt(0.0883024619 * red + 0.2817188376 * green + 0.6299787005 * blue);
  return [
    0.2104542553 * l + 0.793617785 * m - 0.0040720468 * s,
    1.9779984951 * l - 2.428592205 * m + 0.4505937099 * s,
    0.0259040371 * l + 0.7827717662 * m - 0.808675766 * s,
  ];
}

export function distance(a: Lab, b: Lab, lightness = 1): number {
  return lightness * (a[0] - b[0]) ** 2 + (a[1] - b[1]) ** 2 + (a[2] - b[2]) ** 2;
}

export function nearest(colour: Lab, palette: readonly Lab[], lightness = 1): number {
  let best = 0,
    score = Infinity;
  palette.forEach((p, i) => {
    const d = distance(colour, p, lightness);
    if (d < score) {
      best = i;
      score = d;
    }
  });
  return best;
}
