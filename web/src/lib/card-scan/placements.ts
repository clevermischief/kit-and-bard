import { align, type Pair } from "./align";
import { overlap } from "./edges";
import type { Crop, Point } from "./photo";

export interface Placement {
  crop: Crop;
  inliers: number;
  // The outline of a card seen at an angle, when the matches support one (align.ts).
  tilted?: Point[];
}

// Group matches by the pose they imply before fitting, after Lowe, Distinctive
// Image Features from Scale-Invariant Keypoints (2004), §7.3,
// https://doi.org/10.1023/B:VISI.0000029664.99615.94. Lowe votes over position,
// size and orientation. We vote only for the cover's centre on a coarse grid and
// leave size and orientation to the fit. A page of same-series cards shares a
// logo, so one cover's matches land on every card: each card becomes its own
// peak instead of crowding the others out. Grid size and vote floors are ours.
const CELLS = 16,
  FLOOR = 8,
  MOST = 4;

interface Peak {
  x: number;
  y: number;
  votes: number;
}
const beside = (x: number, y: number, peak: Peak) =>
  Math.abs(x - peak.x) <= 1 && Math.abs(y - peak.y) <= 1;

export function placements(
  pairs: Pair[],
  front: { width: number; height: number },
  scene: { width: number; height: number },
) {
  const size = Math.max(scene.width, scene.height) / CELLS,
    cols = Math.ceil(scene.width / size) + 2;
  // One spare cell on every side: the centre of a card at the edge can fall just outside.
  const rows = Math.ceil(scene.height / size) + 2;
  const counts = new Uint16Array(cols * rows),
    cell = new Int32Array(pairs.length).fill(-1);
  let inside = 0;
  pairs.forEach((pair, i) => {
    const cx = Math.floor(pair.cu / size) + 1,
      cy = Math.floor(pair.cv / size) + 1;
    if (cx < 0 || cy < 0 || cx >= cols || cy >= rows) return;
    cell[i] = cy * cols + cx;
    counts[cy * cols + cx] = (counts[cy * cols + cx] ?? 0) + 1;
    inside++;
  });
  // Chance matches spread evenly over the photo. A printed card stands well above that level.
  const chance = (9 * inside) / counts.length,
    floor = Math.max(FLOOR, chance + 3 * Math.sqrt(chance));
  const peaks: Peak[] = [];
  for (let y = 0; y < rows; y++)
    for (let x = 0; x < cols; x++) {
      if (!counts[y * cols + x]) continue;
      let votes = 0;
      for (let ny = Math.max(0, y - 1); ny <= Math.min(rows - 1, y + 1); ny++)
        for (let nx = Math.max(0, x - 1); nx <= Math.min(cols - 1, x + 1); nx++)
          votes += counts[ny * cols + nx] ?? 0;
      if (votes >= floor) peaks.push({ x, y, votes });
    }
  const taken: Peak[] = [],
    found: Placement[] = [];
  for (const peak of peaks.sort((a, b) => b.votes - a.votes)) {
    if (taken.length >= MOST) break;
    if (taken.some((t) => beside(t.x, t.y, peak))) continue;
    taken.push(peak);
    const group = pairs.filter((_, i) => {
      const key = cell[i] ?? -1;
      return key >= 0 && beside(key % cols, Math.floor(key / cols), peak);
    });
    const fit = align(group, front, scene);
    if (fit && !found.some((f) => overlap(f.crop, fit.crop).iou > 0.5)) found.push(fit);
  }
  return found;
}
