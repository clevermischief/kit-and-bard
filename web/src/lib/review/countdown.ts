// The top-ten countdown: every card played falls into a messy pile that fills the
// picture, the pile dims, ten down to two land in a grid, and number one lands over them.
// Each frame depends on its time alone, so the app, the video and the still are one drawing.
import { drawCover } from "./cover";
import { timeText } from "../listening-period";
import { m } from "../paraglide/messages.js";
import { AMBER, CREAM, css, DEEP, NIGHT, over, themeFor, washFor } from "./contrast";
import {
  BOOM,
  DROP,
  FALL,
  FLOOR,
  HUSH,
  LAYOUT,
  LENGTH,
  MOST_PILED,
  ONE,
  OPENING,
  PLAQUE,
  QUIET,
  STEP,
  bounce,
  copyOf,
  cube,
  ease,
  jolt,
  landing,
  outline,
  phase,
  pile,
  placed,
  rays,
  type Fallen,
  type Layout,
} from "./countdown-layout";
import { brand, kicker } from "./frame";
import { COVER, HEIGHTS, INNER, LEFT, Pen, WIDTH, type Look, type Shape } from "./pen";
import { lookOf, namedCards, type CountdownScene, type RankedCard } from "./scene";

export { LENGTH, MOST_PILED, pile, type Fallen };

export interface Countdown {
  draw: (t: number) => void;
  pen: Pen;
}

/** Prepares one countdown on a canvas whose context is already scaled to the 360-unit board. */
export function countdown(
  ctx: CanvasRenderingContext2D,
  scene: CountdownScene,
  shape: Shape,
): Countdown {
  const pen = new Pen(ctx, shape, NIGHT),
    cards = namedCards(scene.report),
    top = cards.slice(0, 10),
    heap = pile(cards.length, HEIGHTS[shape]);
  const looks = heap.cards.map((_, i) =>
    lookOf(scene, cards[i % Math.min(cards.length, MOST_PILED)]?.card_id ?? ""),
  );
  let settled: HTMLCanvasElement | null = null;
  const draw = (t: number) => {
    const drawing = { pen, scene, t, layout: LAYOUT[shape], top };
    pen.words.length = 0;
    if (t < OPENING) {
      drawCover(pen, scene);
      return;
    }
    pen.fill(NIGHT);
    // A pile at rest is one picture: later frames do not draw up to 150 covers again.
    if (t >= FLOOR && settled) ctx.drawImage(settled, 0, 0, WIDTH, pen.height);
    else {
      drawPile(drawing, heap, looks);
      if (t >= FLOOR) settled = copyOf(ctx.canvas);
    }
    const scrim = washOver(drawing);
    stage(drawing);
    topBand(drawing, scrim, LAYOUT[shape].grid - 10, 8); // a card in the air passes under the words
    captions(drawing, heap.cards);
    flash(drawing);
    pen.theme = themeFor(over(NIGHT, scrim, [255, 255, 255]));
    brand(pen, scene);
  };
  return { draw, pen };
}

interface Drawing {
  pen: Pen;
  scene: CountdownScene;
  t: number;
  layout: Layout;
  top: RankedCard[];
}

function drawPile(
  { pen, scene, t }: Drawing,
  heap: { width: number; cards: Fallen[] },
  looks: Look[],
): void {
  const width = heap.width,
    tall = width * COVER,
    start = -tall - 40;
  heap.cards.forEach((card, i) => {
    if (t < card.at) return;
    const u = phase(t, card.at, FALL),
      since = t - card.at - FALL,
      look = looks[i];
    const settle = u >= 1 ? Math.exp(-since / 70) * Math.sin(since / 28) * 5 : 0;
    const x = card.x + card.from * (1 - ease(u)),
      y = start + (card.y - start) * u * u - settle;
    placed(
      pen,
      {
        x: x + width / 2,
        y: y + tall / 2,
        turn: card.turn + (1 - u) * (card.from > 0 ? 200 : -200),
      },
      () => {
        pen.box(-width / 2 - 1, -tall / 2 - 1, width + 2, tall + 3, {
          radius: width * 0.08,
          fill: css([0, 0, 0], 0.35),
        });
        if (look) pen.cover(look, scene.icon, { x: -width / 2, y: -tall / 2, width });
      },
    );
  });
}

/** The dimming over the pile, and the band the brand and captions stand on. It is deep enough
 * for the words over a white cover. */
function washOver(drawing: Drawing): number {
  const { pen, t, layout } = drawing,
    safe = washFor([255, 255, 255]);
  pen.ctx.fillStyle = css(NIGHT, 0.86 * phase(t, FLOOR, 450));
  pen.ctx.fillRect(0, 0, WIDTH, pen.height);
  topBand(drawing, safe, layout.caption + 44, 24);
  return safe;
}

function topBand({ pen }: Drawing, strength: number, height: number, fade: number): void {
  const shade = pen.ctx.createLinearGradient(0, 0, 0, height + fade);
  shade.addColorStop(0, css(NIGHT, strength));
  shade.addColorStop(height / (height + fade), css(NIGHT, strength));
  shade.addColorStop(1, css(NIGHT, 0));
  pen.ctx.fillStyle = shade;
  pen.ctx.fillRect(0, 0, WIDTH, height + fade);
}

/** The grid and number one, jolted by each landing. */
function stage(drawing: Drawing): void {
  const { pen, t } = drawing;
  let x = jolt(t - ONE, 11),
    y = jolt(t - ONE + 9, 8);
  for (let i = 0; i < 9; i++) {
    x += jolt(t - landing(i), 3.5);
    y += jolt(t - landing(i) + 9, 4.5);
  }
  placed(pen, { x, y }, () => {
    ghost(drawing);
    // Cards still in the air go over the ones that have landed.
    for (const i of [...Array(9).keys()].sort(
      (a, b) => Number(t < landing(a)) - Number(t < landing(b)),
    ))
      gridCard(drawing, i);
    const dim = 0.34 * phase(t, QUIET, HUSH) * (1 - 0.6 * phase(t, ONE, 260));
    pen.ctx.fillStyle = css(DEEP, dim);
    pen.ctx.fillRect(-20, -20, WIDTH + 40, pen.height + 40);
    numberOne(drawing);
  });
}

function gridCard({ pen, scene, t, layout, top }: Drawing, i: number): void {
  const hit = landing(i),
    u = phase(t, hit - DROP, DROP),
    after = t - hit,
    card = top[9 - i];
  if (u <= 0 || !card) return;
  const width = layout.card,
    tall = width * COVER,
    column = i % 3,
    row = Math.floor(i / 3),
    side = i % 2 ? 1 : -1;
  // Number one's landing pushes the others outward and up, clear of its name panel.
  const push = bounce(phase(t, ONE, 260)) * (t >= ONE ? 1 : 0),
    end = Math.min(1, (layout.plaque - 12 - layout.grid) / (tall * 3 + layout.gap * 2)),
    shrink = 1 - push * (1 - end);
  const step = width + layout.gap,
    x = WIDTH / 2 + (column - 1) * (step + push * (INNER / 2 - (width * end) / 2 - step));
  const y = layout.grid + (row * (tall + layout.gap) + tall / 2) * shrink - (1 - cube(u)) * 46;
  const squash =
    after >= 0 && after < 260 ? 1 - 0.07 * Math.exp(-after / 60) * Math.cos(after / 22) : 1;
  placed(
    pen,
    {
      x,
      y,
      turn: side * (1.5 + push * 4 + 13 * (1 - cube(u))),
      size: (2.7 - 1.7 * cube(u)) * squash * shrink,
      alpha: u * 3.2,
    },
    () => {
      pen.cover(lookOf(scene, card.card_id), scene.icon, {
        x: -width / 2,
        y: -tall / 2,
        width,
        shadow: true,
      });
      if (after >= 0)
        placed(pen, { x: -width / 2 + 4, y: -tall / 2 + 4, size: bounce(phase(t, hit, 240)) }, () =>
          pen.badge(String(10 - i), 0, 0, 22, CREAM),
        );
    },
  );
  const ring = phase(t, hit, 420);
  if (after >= 0 && ring < 1)
    placed(pen, { x, y, size: 0.7 + 1.5 * ease(ring), alpha: 0.75 * (1 - ring) }, () =>
      outline(pen, width, tall),
    );
}

/** The big pale numeral behind each landing. It is decoration: the caption says the number. */
function ghost({ pen, t, layout }: Drawing): void {
  const i = landed(t);
  if (i < 0 || t >= ONE) return;
  const quiet = t >= QUIET,
    after = t - landing(i),
    tall = layout.card * COVER * 3 + layout.gap * 2;
  const alpha = quiet ? 0.1 + 0.08 * Math.sin(t / 60) : 0.2 * (1 - phase(after, 60, 420));
  const size = quiet
    ? 1.05 + phase(t, QUIET, HUSH + BOOM) * 0.5
    : 1.5 - 0.5 * ease(phase(after, 0, 300));
  placed(pen, { x: WIDTH / 2, y: layout.grid + tall / 2, size, alpha }, () => {
    const c = pen.ctx;
    c.font = `800 ${i === 0 && !quiet ? 200 : 260}px "Plus Jakarta Sans Variable", system-ui, sans-serif`;
    c.textAlign = "center";
    c.textBaseline = "middle";
    c.fillStyle = css(CREAM);
    c.fillText(quiet ? "1" : String(10 - i), 0, 0);
  });
}

function landed(t: number): number {
  return t < landing(0) ? -1 : Math.min(8, Math.floor((t - landing(0)) / STEP));
}

function numberOne({ pen, scene, t, layout, top }: Drawing): void {
  const card = top[0],
    u = phase(t, ONE - BOOM, BOOM),
    after = t - ONE;
  if (!card || u <= 0) return;
  const width = layout.big,
    tall = width * COVER,
    x = WIDTH / 2,
    y = layout.middle;
  if (after >= 0)
    placed(
      pen,
      { x, y, turn: t / 160, size: bounce(phase(t, ONE, 420)) * (1 + 0.02 * Math.sin(t / 420)) },
      () => rays(pen, width * 1.1),
    );
  const squash =
    after >= 0 && after < 320 ? 1 - 0.09 * Math.exp(-after / 75) * Math.cos(after / 24) : 1;
  placed(
    pen,
    {
      x,
      y: y - (1 - cube(u)) * 90,
      turn: -4 + 18 * (1 - cube(u)),
      size: (3.4 - 2.4 * cube(u)) * squash,
      alpha: u * 2.6,
    },
    () => {
      pen.cover(lookOf(scene, card.card_id), scene.icon, {
        x: -width / 2,
        y: -tall / 2,
        width,
        shadow: true,
      });
      if (after >= 0)
        placed(
          pen,
          { x: -width / 2 + 8, y: -tall / 2 + 8, size: bounce(phase(t, ONE + 60, 280)) },
          () => pen.badge("1", 0, 0, 42),
        );
    },
  );
}

function captions(drawing: Drawing, heap: Fallen[]): void {
  const { pen, scene, t, layout, top } = drawing;
  pen.theme = themeFor(over(NIGHT, washFor([255, 255, 255]), [255, 255, 255]));
  const line = (small: string, large: string, alpha: number) =>
    placed(pen, { x: 0, y: 0, alpha }, () => {
      const under = kicker(pen, small, layout.caption);
      if (large) pen.text(large, LEFT, under + 3, { size: 18, spacing: -0.01 });
    });
  const i = landed(t),
    card = top[9 - i];
  if (t >= ONE) line(m.review_countdown_title(), "", 1);
  else if (t >= QUIET) line(m.review_countdown_one(), "", 1);
  else if (card && i >= 0)
    line(
      m.review_countdown_number({ number: 10 - i }),
      `${lookOf(scene, card.card_id).title} · ${timeText(card.milliseconds, "hours", scene.locale)}`,
      phase(t, landing(i), 120),
    );
  else line(m.review_countdown_start(), m.review_countdown_start_sub(), phase(t, FLOOR + 150, 300));
  counter(drawing, heap);
  plaque(drawing);
}

/** The number of different cards, climbing while the pile grows. */
function counter({ pen, scene, t, layout }: Drawing, heap: Fallen[]): void {
  const alpha = phase(t, 300, 300) * (1 - phase(t, FLOOR - 100, 300));
  if (alpha <= 0) return;
  const down = heap.filter((card) => t >= card.at + FALL * 0.8).length,
    total = scene.report.cards;
  placed(
    pen,
    { x: LEFT, y: layout.caption + 4 + (1 - ease(phase(t, 300, 400))) * 12, alpha },
    () => {
      const size = pen.tight ? 60 : 84,
        words = { size: 14.5, weight: 500, body: true, on: DEEP, width: INNER - 40 };
      pen.box(
        0,
        0,
        Math.min(INNER, pen.measure(m.review_countdown_count(), words) + 36),
        size + 46,
        { radius: 16, fill: css(DEEP), stroke: css(AMBER, 0.6) },
      );
      pen.text(String(Math.round((down / heap.length) * total)), 16, 10, {
        size,
        spacing: -0.045,
        leading: 1,
        on: DEEP,
      });
      pen.text(m.review_countdown_count(), 16, size + 16, words);
    },
  );
}

function plaque({ pen, scene, t, layout, top }: Drawing): void {
  const card = top[0],
    u = phase(t, ONE + PLAQUE, 360);
  if (!card || u <= 0) return;
  placed(pen, { x: LEFT, y: layout.plaque + (1 - bounce(u)) * 26, alpha: u }, () => {
    const width = INNER - 30;
    pen.box(0, 0, INNER, 84, { radius: 14, fill: css(DEEP), stroke: css(AMBER, 0.6) });
    const under = pen.text(m.review_countdown_first().toLocaleUpperCase(), 15, 11, {
      size: 10,
      weight: 700,
      spacing: 0.1,
      ink: "accent",
      on: DEEP,
      width,
    });
    const title = pen.text(lookOf(scene, card.card_id).title, 15, under + 2, {
      size: pen.shape === "story" ? 26 : 23,
      spacing: -0.02,
      on: DEEP,
      width,
      leading: 1.1,
    });
    pen.text(
      `${timeText(card.milliseconds, "hours", scene.locale)} · ${m.review_played_on({ days: card.days, total: scene.report.days_counted })}`,
      15,
      title + 3,
      { size: 13, weight: 500, body: true, on: DEEP, width },
    );
  });
}

function flash({ pen, t, layout }: Drawing): void {
  if (t < ONE || t > ONE + 1500) return;
  const c = pen.ctx,
    glow = c.createRadialGradient(
      WIDTH / 2,
      layout.middle,
      0,
      WIDTH / 2,
      layout.middle,
      pen.height * 0.6,
    );
  const strength = 0.55 * Math.exp(-(t - ONE) / 260);
  glow.addColorStop(0, css([255, 238, 204], strength));
  glow.addColorStop(1, css([255, 238, 204], 0));
  c.fillStyle = glow;
  c.fillRect(0, 0, WIDTH, pen.height);
}
