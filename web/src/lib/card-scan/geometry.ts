import type { Crop } from "./photo";
import { overlap } from "./edges";

function sameSize(a: Crop, b: Crop) {
  const w = (a.right - a.left) / (b.right - b.left),
    h = (a.bottom - a.top) / (b.bottom - b.top);
  return w > 0.68 && w < 1.5 && h > 0.68 && h < 1.5;
}
function orient(box: Crop, near: Crop): Crop {
  const a = near.corners?.[0],
    b = near.corners?.[1];
  if (!a || !b) return box;
  const dx = b.x - a.x,
    dy = b.y - a.y;
  const turns = Math.abs(dx) >= Math.abs(dy) ? (dx >= 0 ? 0 : 2) : dy >= 0 ? 1 : 3;
  if (!turns) return box;
  const corners = [
    { x: box.left, y: box.top },
    { x: box.right, y: box.top },
    { x: box.right, y: box.bottom },
    { x: box.left, y: box.bottom },
  ];
  return { ...box, corners: [...corners.slice(turns), ...corners.slice(0, turns)] };
}

export function collectionFaces(verified: Crop[], outlines: Crop[]) {
  const result = [...verified];
  for (const box of outlines) {
    if (result.some((c) => overlap(c, box).contained > 0.52)) continue;
    const near = verified
      .filter((c) => sameSize(box, c))
      .sort(
        (a, b) =>
          Math.hypot(a.left - box.left, a.top - box.top) -
          Math.hypot(b.left - box.left, b.top - box.top),
      )[0];
    if (!near && verified.length >= 2) continue;
    result.push(near ? orient(box, near) : box);
  }
  return result.sort((a, b) => a.top - b.top || a.left - b.left).slice(0, 32);
}
