import type { Point } from "./photo";

// The share of a card's narrow side taken by its rounded corner. A card is
// 54 mm wide with corners of about 3 mm radius.
const ROUND = 0.06;

// An SVG path along a card's four corners with rounded corners like the card's
// own, so the outline lies on the card's edge instead of standing out at the
// corners. Corners come in percent of the frame; the path is in frame pixels so
// the rounding is circular.
export function outlinePath(corners: readonly Point[], frame: { width: number; height: number }) {
  const points = corners.map((p) => ({
    x: (p.x * frame.width) / 100,
    y: (p.y * frame.height) / 100,
  }));
  if (points.length < 3) return "";
  const side = (a: Point, b: Point) => Math.hypot(b.x - a.x, b.y - a.y),
    at = (i: number) => points[(i + points.length) % points.length] ?? { x: 0, y: 0 },
    radius = ROUND * Math.min(...points.map((p, i) => side(p, at(i + 1))));
  // The point `radius` along the edge from corner `i` towards corner `j`.
  const towards = (i: number, j: number) => {
    const from = at(i),
      to = at(j),
      length = side(from, to) || 1;
    return `${(from.x + ((to.x - from.x) * radius) / length).toFixed(1)} ${(from.y + ((to.y - from.y) * radius) / length).toFixed(1)}`;
  };
  const parts = points.map(
    (corner, i) =>
      `${i ? "L" : "M"}${towards(i, i - 1)} Q${corner.x.toFixed(1)} ${corner.y.toFixed(1)} ${towards(i, i + 1)}`,
  );
  return parts.join(" ") + " Z";
}
