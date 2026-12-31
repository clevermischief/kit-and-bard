// Pixel Lab's colour picker maths: hue, saturation and brightness (HSV) to and from the
// "#rrggbb" colours the editor uses, the hex field's forgiving parser, and the two picker
// pictures. Icon colours are content, so the gradients are drawn here and not from tokens.
// Opaque only: half-transparent pixels require layer support.

/** Hue in degrees [0, 360); saturation and brightness from 0 to 1. */
export interface Hsv {
  h: number;
  s: number;
  v: number;
}

const clamp = (n: number, lo: number, hi: number) => Math.min(hi, Math.max(lo, n));
const byte = (n: number) => Math.round(clamp(n, 0, 1) * 255);
const hex2 = (n: number) => n.toString(16).padStart(2, "0");

export function hsvToRgb({ h, s, v }: Hsv): [number, number, number] {
  const f = (n: number) => {
    const k = (n + h / 60) % 6;
    return v - v * s * Math.max(0, Math.min(k, 4 - k, 1));
  };
  return [byte(f(5)), byte(f(3)), byte(f(1))];
}

/** The colour as HSV. Greys and black have no hue of their own, so they keep `hue`. */
export function rgbToHsv(r: number, g: number, b: number, hue = 0): Hsv {
  const [rr, gg, bb] = [r / 255, g / 255, b / 255];
  const max = Math.max(rr, gg, bb),
    d = max - Math.min(rr, gg, bb);
  const s = max === 0 ? 0 : d / max;
  if (d === 0) return { h: hue, s, v: max };
  let h = max === rr ? (gg - bb) / d : max === gg ? (bb - rr) / d + 2 : (rr - gg) / d + 4;
  h = (h * 60 + 360) % 360;
  return { h, s, v: max };
}

export function hsvToHex(c: Hsv): string {
  return "#" + hsvToRgb(c).map(hex2).join("");
}

/** The hex field's text as "#rrggbb": accepts "#abc", "abc", "AABBCC" and spaces around it. */
export function readHex(text: string): string | undefined {
  const m = /^#?([0-9a-f]{3}|[0-9a-f]{6})$/i.exec(text.trim());
  if (!m?.[1]) return undefined;
  const digits = m[1].length === 3 ? [...m[1]].map((d) => d + d).join("") : m[1];
  return "#" + digits.toLowerCase();
}

/** "#rrggbb" (any alpha dropped) as HSV, keeping `hue` for greys; undefined if not a colour. */
export function hexToHsv(hex: string, hue = 0): Hsv | undefined {
  const m = /^#([0-9a-f]{2})([0-9a-f]{2})([0-9a-f]{2})(?:[0-9a-f]{2})?$/i.exec(hex);
  if (!m) return undefined;
  const [r, g, b] = [m[1], m[2], m[3]].map((d) => parseInt(d ?? "0", 16)) as [
    number,
    number,
    number,
  ];
  return rgbToHsv(r, g, b, hue);
}

/** One key press on the square or the hue slider; Shift takes bigger steps. */
export function stepHsv(
  c: Hsv,
  key: string,
  shift: boolean,
  axis: "plane" | "hue",
): Hsv | undefined {
  const sv = shift ? 0.1 : 0.01,
    deg = shift ? 10 : 1;
  if (axis === "hue") {
    const h = {
      ArrowRight: c.h + deg,
      ArrowUp: c.h + deg,
      ArrowLeft: c.h - deg,
      ArrowDown: c.h - deg,
      Home: 0,
      End: 359,
    }[key];
    return h === undefined ? undefined : { ...c, h: clamp(Math.round(h), 0, 359) };
  }
  switch (key) {
    case "ArrowRight":
      return { ...c, s: clamp(c.s + sv, 0, 1) };
    case "ArrowLeft":
      return { ...c, s: clamp(c.s - sv, 0, 1) };
    case "ArrowUp":
      return { ...c, v: clamp(c.v + sv, 0, 1) };
    case "ArrowDown":
      return { ...c, v: clamp(c.v - sv, 0, 1) };
    default:
      return undefined;
  }
}

/** Where a pointer is over an element, as fractions from 0 to 1 across and down. */
export function pointerAt(
  event: { clientX: number; clientY: number },
  box: DOMRect,
): [number, number] {
  return [
    clamp((event.clientX - box.left) / (box.width || 1), 0, 1),
    clamp((event.clientY - box.top) / (box.height || 1), 0, 1),
  ];
}

/** The saturation (across) and brightness (up) square for one hue. */
export function drawPlane(ctx: CanvasRenderingContext2D, hue: number): void {
  const { width: w, height: h } = ctx.canvas;
  ctx.fillStyle = hsvToHex({ h: hue, s: 1, v: 1 });
  ctx.fillRect(0, 0, w, h);
  const white = ctx.createLinearGradient(0, 0, w, 0);
  white.addColorStop(0, "rgba(255,255,255,1)");
  white.addColorStop(1, "rgba(255,255,255,0)");
  ctx.fillStyle = white;
  ctx.fillRect(0, 0, w, h);
  const black = ctx.createLinearGradient(0, 0, 0, h);
  black.addColorStop(0, "rgba(0,0,0,0)");
  black.addColorStop(1, "rgba(0,0,0,1)");
  ctx.fillStyle = black;
  ctx.fillRect(0, 0, w, h);
}

/** The rainbow strip for the hue slider, left (0°) to right (360°). */
export function drawHue(ctx: CanvasRenderingContext2D): void {
  const { width: w, height: h } = ctx.canvas;
  const strip = ctx.createLinearGradient(0, 0, w, 0);
  for (let deg = 0; deg <= 360; deg += 60)
    strip.addColorStop(deg / 360, hsvToHex({ h: deg % 360, s: 1, v: 1 }));
  ctx.fillStyle = strip;
  ctx.fillRect(0, 0, w, h);
}
