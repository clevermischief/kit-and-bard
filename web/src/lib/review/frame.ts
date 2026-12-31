// The parts every review picture shares: the brand line, and the covers behind the words.
import { css, lightestBlock, NIGHT, over, themeFor, washFor, type Colour } from "./contrast";
import { COVER, INNER, LEFT, WIDTH, type Pen } from "./pen";
import { backgroundIDs, lookOf, type Scene, type TileSize } from "./scene";
import { m } from "../paraglide/messages.js";
import { timeParts } from "../listening-period";

/** Icon, name and period in the top left. Returns where the picture itself starts. */
export function brand(
  pen: Pen,
  scene: Pick<Scene, "icon" | "period">,
  who = "",
  top = pen.top,
): number {
  const x = LEFT + 45;
  if (scene.icon) pen.ctx.drawImage(scene.icon, LEFT, top, 36, 36);
  const name = { size: 16, spacing: -0.01, leading: 1, width: 80 };
  pen.text("Kit", x, top + 3, { ...name, ink: "kit" });
  const kit = pen.measure("Kit ", name);
  pen.text("&", x + kit, top + 3, { ...name, weight: 600 });
  pen.text("Bard", x + kit + pen.measure("& ", { ...name, weight: 600 }), top + 3, {
    ...name,
    ink: "accent",
  });
  pen.text(scene.period.toLocaleUpperCase(), x, top + 23, {
    size: 9.5,
    weight: 700,
    body: true,
    spacing: 0.06,
    leading: 1.1,
    width: INNER - 45,
  });
  if (who)
    pen.text(who, LEFT + INNER, top + 4, {
      size: 11,
      weight: 600,
      body: true,
      align: "right",
      width: 150,
    });
  return top + (pen.tight ? 50 : 58);
}

export function kicker(
  pen: Pen,
  text: string,
  y: number,
  size = 11,
  at = { x: LEFT, width: INNER },
): number {
  return pen.text(text.toLocaleUpperCase(), at.x, y, {
    size,
    weight: 700,
    spacing: 0.1,
    ink: "accent",
    width: at.width,
  });
}

export function heading(pen: Pen, above: string, title: string, y: number, lines = 2): number {
  const under = kicker(pen, above, y);
  return pen.text(title, LEFT, under + 5, {
    size: pen.tight ? 25 : 30,
    spacing: -0.025,
    leading: 1.06,
    lines,
  });
}

export function sub(pen: Pen, text: string, y: number, lines = 2): number {
  if (!text) return y;
  return pen.text(text, LEFT, y + 5, { size: 13.5, weight: 500, body: true, leading: 1.35, lines });
}

/** A time with big figures and small units. */
export function bigTime(
  pen: Pen,
  ms: number,
  at: { x: number; y: number; size: number; width?: number },
  long = false,
): number {
  const parts = timeParts(ms, long && ms >= 86400000 ? "days" : "hours"),
    width = at.width ?? INNER;
  const figure = (size: number) => ({ size, spacing: -0.04, leading: 1 }),
    unit = (size: number) => ({ size: size * 0.46, leading: 1 });
  const full = (size: number) =>
    parts.reduce(
      (sum, p) =>
        sum + pen.measure(p.value, figure(size)) + pen.measure(p.unit, unit(size)) + size * 0.16,
      -size * 0.1,
    );
  let size = at.size;
  while (full(size) > width && size > 12) size *= 0.95;
  let x = at.x;
  for (const part of parts) {
    pen.text(part.value, x, at.y, figure(size));
    x += pen.measure(part.value, figure(size)) + size * 0.06;
    pen.text(part.unit, x, at.y + size * 0.432, { ...unit(size), ink: "accentLarge" });
    x += pen.measure(part.unit, unit(size)) + size * 0.1;
  }
  return at.y + size;
}

/** The parent's own line, where a picture has room for it. */
export function note(pen: Pen, scene: Scene, y: number): number {
  return scene.choices.note && y < pen.bottom - 16 ? sub(pen, scene.choices.note, y) : y;
}

const TILES: Record<TileSize, number> = { small: 62, medium: 83, large: 118 };
/** Where the wash starts to fade: no words go below it. */
const FADE = { story: 0.78, post: 0.84, square: 0.9 } as const;

/** The period's covers under a night wash just deep enough for the words. Plain night without covers. */
export function coverGround(pen: Pen, scene: Scene, full = false): void {
  pen.fill(NIGHT);
  const ids = backgroundIDs(scene);
  if (!ids.length) return;
  tiles(pen, scene, ids);
  const fade = full ? 0.97 : FADE[pen.shape],
    lightest = behindWords(pen, fade),
    wash = washFor(lightest),
    c = pen.ctx;
  const shade = c.createLinearGradient(0, 0, 0, pen.height);
  shade.addColorStop(0, css(NIGHT, wash));
  shade.addColorStop(fade, css(NIGHT, wash));
  shade.addColorStop(1, css(NIGHT, 0.26));
  c.fillStyle = shade;
  c.fillRect(0, 0, WIDTH, pen.height);
  pen.theme = themeFor(over(NIGHT, wash, lightest));
}

function tiles(pen: Pen, scene: Scene, ids: readonly string[]): void {
  const c = pen.ctx,
    width = TILES[scene.choices.tile],
    gap = 9,
    height = width * COVER;
  const reach = Math.hypot(WIDTH, pen.height) / 2,
    columns = Math.ceil(reach / (width + gap)),
    rows = Math.ceil(reach / (height + gap));
  const shift = Math.max(1, Math.round(ids.length * 0.38)); // so one cover does not sit above itself
  c.save();
  c.translate(WIDTH / 2, pen.height / 2);
  if (scene.choices.tilted) c.rotate((-12 * Math.PI) / 180);
  for (let row = -rows; row < rows; row++) {
    for (let column = -columns; column < columns; column++) {
      const id = ids[(column + columns + (row + rows) * shift) % ids.length] ?? "";
      pen.cover(lookOf(scene, id), scene.icon, {
        x: column * (width + gap),
        y: row * (height + gap),
        width,
      });
    }
  }
  c.restore();
}

/** The lightest part of what is drawn where words can stand. */
function behindWords(pen: Pen, fade: number): Colour {
  const scale = pen.ctx.getTransform().a,
    width = Math.max(1, Math.round(WIDTH * scale)),
    height = Math.max(1, Math.round(pen.height * fade * scale));
  return lightestBlock(
    pen.ctx.getImageData(0, 0, width, height).data,
    width,
    height,
    Math.max(2, Math.round(5 * scale)),
  );
}

export function times(count: number): string {
  return count === 1 ? m.review_times_one() : m.review_times({ count });
}
