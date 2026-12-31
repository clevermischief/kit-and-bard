import { overlap } from "./edges";
import { artworkScale, canvas, cropPhoto, hasPrintedDetail, type Crop } from "./photo";
import { findFaces } from "./outlines";

export function shortEdge(crop: Crop, photo: { width: number; height: number }) {
  const [tl, tr, br, bl] = crop.corners ?? [];
  const w = photo.width / 100,
    h = photo.height / 100;
  const distance = (a: { x: number; y: number }, b: typeof a) =>
    Math.hypot((a.x - b.x) * w, (a.y - b.y) * h);
  const edge =
    tl && tr && br && bl
      ? Math.min(
          (distance(tl, tr) + distance(bl, br)) / 2,
          (distance(tl, bl) + distance(tr, br)) / 2,
        )
      : Math.min((crop.right - crop.left) * w, (crop.bottom - crop.top) * h);
  return edge * artworkScale(photo);
}

// A framing hint, calibrated on stills. This never rejects a match or a crop.
export const suggestedShortEdge = 200;

export function inspectStill(source: HTMLCanvasElement) {
  const scale = 280 / Math.max(source.width, source.height);
  const ctx = canvas(source.width * scale, source.height * scale);
  ctx.drawImage(source, 0, 0, ctx.canvas.width, ctx.canvas.height);
  const tiny: Crop[] = [];
  const outlines = findFaces(ctx.getImageData(0, 0, ctx.canvas.width, ctx.canvas.height), tiny);
  return { outlines, candidates: [...outlines, ...tiny] };
}

// Below the normal crop cutoff, require two separate, similarly sized printed
// rectangles before suggesting a closer shot. Interior art and blank pockets
// must not turn a successful photo into a warning.
export function hasSmallGroup(source: HTMLCanvasElement, candidates: Crop[], processed: Crop[]) {
  const found: { box: Crop; size: number }[] = [];
  // A coloured table can produce an outline spanning the entire frame. That
  // outline supplies no evidence that the small fronts inside it were read.
  const fronts = processed.filter(
    (c) => c.verifiedID || (c.right - c.left) * (c.bottom - c.top) < 0.93 * 100 * 100,
  );
  for (const box of candidates) {
    if (fronts.some((c) => overlap(c, box).contained > 0.5)) continue;
    const size = shortEdge(box, source);
    if (size <= 0 || size >= suggestedShortEdge || !hasPrintedDetail(cropPhoto(source, box)))
      continue;
    if (
      found.some(
        (c) =>
          overlap(c.box, box).contained < 0.2 &&
          Math.min(c.size, size) >= 0.7 * Math.max(c.size, size),
      )
    )
      return true;
    found.push({ box, size });
  }
  return false;
}
