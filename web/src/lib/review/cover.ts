import { m } from "../paraglide/messages.js";
import { AMBER, css, NIGHT } from "./contrast";
import { brand } from "./frame";
import { INNER, Pen, WIDTH } from "./pen";
import type { Scene } from "./scene";

/** A square crop of any shape keeps the title and dates, with the play button between them. */
export function drawCover(pen: Pen, scene: Pick<Scene, "icon" | "period">): void {
  pen.fill(NIGHT);
  brand(pen, scene);
  const mid = pen.height / 2,
    center = WIDTH / 2;
  pen.text(m.review_cover_title(), center, mid - 112, {
    size: 37,
    width: INNER,
    align: "center",
    lines: 2,
    leading: 1.04,
    spacing: -0.035,
  });
  const ctx = pen.ctx;
  for (const [offset, tilt] of [
    [-19, -0.22],
    [-5, -0.05],
    [10, 0.18],
  ] as const) {
    ctx.save();
    ctx.translate(center + offset, mid);
    ctx.rotate(tilt);
    pen.box(-12, -20, 28, 40, { radius: 4, fill: css(NIGHT), stroke: css(AMBER) });
    ctx.restore();
  }
  pen.text(scene.period, center, mid + 44, {
    size: 19,
    width: INNER,
    align: "center",
    lines: 2,
    body: true,
    weight: 650,
  });
}
