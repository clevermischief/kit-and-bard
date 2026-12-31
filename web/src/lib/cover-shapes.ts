// The shapes a picture can be cut to on a cover, as paths about the middle of its box.
import type { Shape } from "./cover-layers";

type Path = (g: CanvasRenderingContext2D, w: number, h: number) => void; // w and h are half the box

const star: Path = (g, w, h) => {
  // A five-pointed star stretched to touch all four sides of its box.
  const points = Array.from({ length: 10 }, (_, i) => {
    const a = (i * Math.PI) / 5,
      r = i % 2 ? 0.5 : 1;
    return [Math.sin(a) * r, -Math.cos(a) * r] as const;
  });
  const wide = Math.sin((2 * Math.PI) / 5),
    low = Math.cos(Math.PI / 5),
    tall = (1 + low) / 2;
  for (const [x, y] of points) g.lineTo((x / wide) * w, ((y + (1 - low) / 2) / tall) * h);
};

const heart: Path = (g, w, h) => {
  g.moveTo(0, h);
  g.bezierCurveTo(-0.55 * w, 0.55 * h, -w, 0.15 * h, -w, -0.4 * h);
  g.bezierCurveTo(-w, -1.17 * h, -0.2 * w, -1.17 * h, 0, -0.55 * h);
  g.bezierCurveTo(0.2 * w, -1.17 * h, w, -1.17 * h, w, -0.4 * h);
  g.bezierCurveTo(w, 0.15 * h, 0.55 * w, 0.55 * h, 0, h);
};

const PATHS: Record<Shape, Path> = {
  none: (g, w, h) => g.rect(-w, -h, 2 * w, 2 * h),
  rounded: (g, w, h) => g.roundRect(-w, -h, 2 * w, 2 * h, 0.24 * Math.min(w, h)),
  circle: (g, w, h) => g.ellipse(0, 0, w, h, 0, 0, 2 * Math.PI),
  arch: (g, w, h) => {
    const r = Math.min(w, h);
    g.moveTo(-w, h);
    g.lineTo(-w, r - h);
    g.ellipse(0, r - h, w, r, 0, Math.PI, 2 * Math.PI);
    g.lineTo(w, h);
  },
  heart,
  star,
};

/** Cuts what is drawn next to a shape in a box about the middle of the drawing. */
export function clipTo(
  g: CanvasRenderingContext2D,
  shape: Shape,
  width: number,
  height: number,
): void {
  g.beginPath();
  PATHS[shape](g, width / 2, height / 2);
  g.closePath();
  g.clip();
}
