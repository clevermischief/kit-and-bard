import { align } from "./align";
import { windowPoints } from "./keypoints";
import type { Point } from "./photo";
import { judge, rules } from "./locate";
import { buckets, collectVotes, type PointIndex, type Print } from "./point-index";

// Once a search has found a card, the live view follows it from frame to frame
// by matching only that card's cover inside a small window around its last
// outline. On a phone video this took about a twentieth of a full search and
// stayed within a pixel or two of it. Window
// margin, size and floors are project choices.
export interface Target {
  print: Print;
  weights: Float32Array | undefined;
  index: PointIndex;
}
export function target(print: Print, weights: Float32Array | undefined): Target {
  return { print, weights, index: buckets([print]) };
}

// A region of the frame in pixels, how much it is enlarged when sampled, and
// where in the frame the card is expected: its centre, its width, and how far
// from that centre a match may place it.
export interface Window {
  x: number;
  y: number;
  width: number;
  height: number;
  scale: number;
  wide: boolean;
  cx: number;
  cy: number;
  edge: number;
  reach: number;
}
// Where to look next: the last outline grown on each side, sampled so the card is
// about as large as its reference picture. A card that was just missed gets a
// wider look.
export function windowFor(
  corners: readonly Point[],
  frame: { width: number; height: number },
  wide = false,
): Window | null {
  const [a, b] = corners;
  if (!a || !b || corners.length < 4) return null;
  const xs = corners.map((p) => (p.x * frame.width) / 100),
    ys = corners.map((p) => (p.y * frame.height) / 100);
  const left = Math.min(...xs),
    top = Math.min(...ys),
    width = Math.max(...xs) - left,
    height = Math.max(...ys) - top;
  const edge = Math.hypot(((b.x - a.x) * frame.width) / 100, ((b.y - a.y) * frame.height) / 100);
  if (edge < 24 || width < 24 || height < 24) return null;
  const grow = wide ? 0.6 : 0.25;
  return {
    x: left - grow * width,
    y: top - grow * height,
    width: (1 + 2 * grow) * width,
    height: (1 + 2 * grow) * height,
    scale: Math.min(2, 176 / edge),
    wide,
    cx: xs.reduce((sum, x) => sum + x, 0) / xs.length,
    cy: ys.reduce((sum, y) => sum + y, 0) / ys.length,
    edge,
    reach: (wide ? 0.7 : 0.4) * edge,
  };
}

export interface Followed {
  // Corners in percent of the whole frame.
  corners: Point[];
  points: number;
  whole: number;
  distinct: number;
}
export interface Look {
  found: Followed | null;
  // Corners visible in the search window.
  detail: number;
}

// Find the card again in the pixels of its window. Covers of one series share a
// logo and layout, so a neighbouring card answers many of this cover's points.
// Only matches that put the cover's centre where the card is expected count, and
// a fit that lands elsewhere, at another size, or on a picture that does not
// agree is not this card. In mobile camera recordings, roughly five of 28 cards
// were followed onto a neighbour without this and never confirmed.
export function follow(
  pixels: ImageData,
  window: Window,
  frame: { width: number; height: number },
  goal: Target,
): Look {
  const levels = windowPoints(pixels, window.wide),
    detail = levels.reduce((sum, level) => sum + level.x.length, 0) / (window.wide ? 2 : 1),
    lost: Look = { found: null, detail };
  const sx = pixels.width / window.width,
    sy = pixels.height / window.height,
    ex = (window.cx - window.x) * sx,
    ey = (window.cy - window.y) * sy,
    reach = window.reach * sx;
  const votes = (collectVotes(levels, [goal.print], goal.index).get(0) ?? []).filter(
    (vote) => Math.hypot(vote.cu - ex, vote.cv - ey) <= reach,
  );
  if (votes.length < 8) return lost;
  const fit = align(votes, goal.print.anchors, pixels);
  if (!fit?.crop.corners || fit.inliers < 10) return lost;
  const judged = judge(pixels, fit, goal.print, goal.weights),
    outline = judged.crop.corners ?? fit.crop.corners;
  const inWindow = outline.map((p) => ({
      x: (p.x / 100) * pixels.width,
      y: (p.y / 100) * pixels.height,
    })),
    [a, b] = inWindow,
    centre = {
      x: inWindow.reduce((sum, p) => sum + p.x, 0) / 4,
      y: inWindow.reduce((sum, p) => sum + p.y, 0) / 4,
    },
    size = a && b ? Math.hypot(b.x - a.x, b.y - a.y) / (window.edge * sx) : 0;
  if (Math.hypot(centre.x - ex, centre.y - ey) > reach || size < 0.7 || size > 1.4) return lost;
  if (judged.distinct < rules.maybe) return lost;
  return {
    found: {
      corners: outline.map((p) => ({
        x: (100 * (window.x + (p.x / 100) * window.width)) / frame.width,
        y: (100 * (window.y + (p.y / 100) * window.height)) / frame.height,
      })),
      points: fit.inliers,
      whole: judged.whole,
      distinct: judged.distinct,
    },
    detail,
  };
}
