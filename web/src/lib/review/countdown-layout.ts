// Timing, layout, pile generation, and drawing primitives for the top-ten countdown.
import { AMBER, css } from "./contrast";
import { COVER, WIDTH, type Pen, type Shape } from "./pen";

export const LENGTH = 12000;
export const OPENING = 1000;
export const PILE = OPENING - 250;
export const PILE_SPAN = 1650;
export const FALL = 520;
export const FLOOR = 3250;
export const GRID = 3700;
export const STEP = 520;
export const DROP = 230;
export const HUSH = 620;
export const BOOM = 300;
export const PLAQUE = 420;
export const landing = (i: number) => GRID + i * STEP + DROP;
export const ONE = landing(8) + STEP + HUSH + BOOM;
export const QUIET = landing(8) + STEP * 0.9;
export const MOST_PILED = 150;

export interface Layout {
  caption: number;
  grid: number;
  card: number;
  gap: number;
  big: number;
  middle: number;
  plaque: number;
}
export const LAYOUT: Record<Shape, Layout> = {
  story: { caption: 146, grid: 196, card: 70, gap: 10, big: 150, middle: 322, plaque: 452 },
  post: { caption: 66, grid: 106, card: 62, gap: 8, big: 122, middle: 208, plaque: 330 },
  square: { caption: 58, grid: 96, card: 50, gap: 6, big: 98, middle: 178, plaque: 264 },
};

export const clamp = (x: number) => Math.max(0, Math.min(1, x));
export const phase = (t: number, start: number, length: number) => clamp((t - start) / length);
export const cube = (u: number) => u * u * u;
export const ease = (u: number) => 1 - (1 - u) ** 3;
export const bounce = (u: number) => 1 + 2.4 * (u - 1) ** 3 + 1.4 * (u - 1) ** 2;
export const jolt = (dt: number, size: number) =>
  dt < 0 || dt > 420 ? 0 : size * Math.exp(-dt / 90) * Math.sin(dt / 14);

function random(seed: number): () => number {
  let state = seed;
  return () => (state = (state * 1103515245 + 12345) & 0x7fffffff) / 0x7fffffff;
}

export interface Fallen {
  x: number;
  y: number;
  turn: number;
  from: number;
  at: number;
}

/** Where each card of the pile lands. Rows fill from the floor up, and a full layer gets the
 * next one on top; fewer cards are drawn bigger, so the picture always fills. */
export function pile(count: number, height: number): { width: number; cards: Fallen[] } {
  const next = random(3),
    n = Math.max(1, Math.min(MOST_PILED, count)),
    layers = 1.9;
  const width = Math.max(62, Math.min(150, Math.sqrt((WIDTH * height * layers) / (n * COVER)))),
    tall = width * COVER;
  const columns = Math.max(2, Math.ceil(WIDTH / (width * 0.82))),
    rows = Math.max(2, Math.ceil(height / (tall * 0.78)));
  // Ten big cards still leave gaps, so a small pile is dealt again until the floor is covered.
  const total = Math.max(n, columns * rows),
    stepX = (WIDTH - width * 0.76) / (columns - 1),
    stepY = (height - tall * 0.7) / (rows - 1);
  const pace = Math.min(60, PILE_SPAN / total),
    cards: Fallen[] = [];
  for (let layer = 0; cards.length < total; layer++) {
    for (let row = 0; row < rows; row++) {
      const order = Array.from({ length: columns }, (_, i) => ({ i, key: next() })).sort(
        (a, b) => a.key - b.key,
      );
      const odd = layer % 2 ? 0.5 : 0;
      for (const { i } of order) {
        cards.push({
          x: -width * 0.12 + (i + odd) * stepX + (next() - 0.5) * 22,
          y: height - tall * 0.9 - (row + odd) * stepY + (next() - 0.5) * 22,
          turn: (next() - 0.5) * 64,
          from: (next() - 0.5) * 150,
          at: PILE + cards.length * pace + (next() - 0.5) * pace,
        });
      }
    }
  }
  return { width, cards: cards.slice(0, total) };
}

export function copyOf(canvas: HTMLCanvasElement): HTMLCanvasElement | null {
  const copy = document.createElement("canvas");
  copy.width = canvas.width;
  copy.height = canvas.height;
  const ctx = copy.getContext("2d");
  ctx?.drawImage(canvas, 0, 0);
  return ctx ? copy : null;
}

/** Draws around a point: moved, turned (degrees), sized and faded. */
export function placed(
  pen: Pen,
  at: { x: number; y: number; turn?: number; size?: number; alpha?: number },
  draw: () => void,
): void {
  const c = pen.ctx;
  if (at.alpha !== undefined && at.alpha <= 0) return;
  c.save();
  c.globalAlpha = clamp(at.alpha ?? 1);
  c.translate(at.x, at.y);
  if (at.turn) c.rotate((at.turn * Math.PI) / 180);
  if (at.size !== undefined) c.scale(at.size, at.size);
  draw();
  c.restore();
}

export function outline(pen: Pen, width: number, tall: number): void {
  pen.box(-width / 2 - 5, -tall / 2 - 5, width + 10, tall + 10, { radius: 11, stroke: css(AMBER) });
}

export function rays(pen: Pen, radius: number): void {
  const c = pen.ctx,
    glow = c.createRadialGradient(0, 0, radius * 0.45, 0, 0, radius);
  glow.addColorStop(0, css(AMBER, 0.85));
  glow.addColorStop(1, css(AMBER, 0));
  c.fillStyle = glow;
  c.beginPath();
  for (let i = 0; i < 20; i++) {
    const angle = (i * Math.PI) / 10;
    c.moveTo(0, 0);
    c.arc(0, 0, radius, angle, angle + Math.PI / 20);
  }
  c.fill();
}
