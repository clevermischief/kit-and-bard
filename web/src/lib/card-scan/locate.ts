import { agreementOf, greyGrid, tileScores } from "./agreement";
import { overlap } from "./edges";
import type { Anchors } from "./keypoints";
import type { Crop, Point } from "./photo";
import { placements, type Placement } from "./placements";
import { collectVotes, type PointIndex, type Print } from "./point-index";

export interface CoverIndex {
  prints: Print[];
  buckets: PointIndex;
  weights: Float32Array[];
}

// Calibrated on household photos.
export const rules = {
  // Matching points a placement needs before its picture is compared at all.
  points: 10,
  // Identified: at least half of the distinguishing parts agree, on firm geometry.
  sure: 0.5,
  surePoints: 12,
  // Offered for review below that. A rival this close also sends a card to review.
  maybe: 0.35,
  margin: 0.15,
  // A printed card none of the library covers explains, such as a series title
  // the household does not own. It is kept as a face for reading and review.
  cardWhole: 0.35,
  cardPoints: 15,
};

interface Fit {
  crop: Crop;
  print: number;
  points: number;
  whole: number;
  distinct: number;
}

function around(corners: Point[]): Crop {
  const xs = corners.map((p) => p.x),
    ys = corners.map((p) => p.y);
  return {
    left: Math.max(0, Math.min(...xs)),
    top: Math.max(0, Math.min(...ys)),
    right: Math.min(100, Math.max(...xs)),
    bottom: Math.min(100, Math.max(...ys)),
    corners,
  };
}
const average = (scores: Float32Array) => {
  let sum = 0,
    count = 0;
  for (const score of scores)
    if (!Number.isNaN(score)) {
      sum += score;
      count++;
    }
  return count ? sum / count : 0;
};
// Compare the cover's picture with the photo inside a placement. A placement can
// offer two outlines: the affine one, and a tilted one for a card seen at an
// angle. The one in which the picture agrees better is the card's outline. On
// household photos and recorded phone frames the tilted outline agreed better
// for 40 of 56 cards and worse for 5.
export function judge(
  scene: { width: number; height: number; data: Uint8ClampedArray },
  place: Placement,
  print: Print,
  weights: Float32Array | undefined,
) {
  const flat = tileScores(greyGrid(scene, place.crop.corners), print.grid),
    slanted = place.tilted && tileScores(greyGrid(scene, place.tilted), print.grid);
  if (place.tilted && slanted && average(slanted) > average(flat))
    return { crop: around(place.tilted), ...agreementOf(slanted, weights) };
  return { crop: place.crop, ...agreementOf(flat, weights) };
}

// What one placement is, given the other covers that fit the same spot.
function verdict(fit: Fit, all: Fit[], prints: Print[]): Crop {
  const ids = prints[fit.print]?.ids ?? [],
    key = prints[fit.print]?.key;
  const face: Crop = {
    ...fit.crop,
    ...(key ? { via: key } : {}),
    evidence: { points: fit.points, whole: fit.whole, distinct: fit.distinct },
  };
  if (fit.distinct < rules.maybe) return face;
  const rivals = all.filter(
    (other) =>
      other.print !== fit.print &&
      prints[other.print]?.ids.some((id) => !ids.includes(id)) &&
      other.distinct >= rules.maybe &&
      other.distinct >= fit.distinct - rules.margin &&
      overlap(other.crop, fit.crop).iou > 0.5,
  );
  if (
    fit.distinct >= rules.sure &&
    fit.points >= rules.surePoints &&
    !rivals.length &&
    ids.length === 1
  )
    return { ...face, verifiedID: ids[0] ?? "" };
  return {
    ...face,
    candidates: [...new Set([...ids, ...rivals.flatMap((r) => prints[r.print]?.ids ?? [])])].slice(
      0,
      6,
    ),
  };
}

function choose(fits: Fit[], prints: Print[]) {
  const order = [...fits].sort((a, b) => b.distinct - a.distinct || b.points - a.points),
    chosen: Crop[] = [];
  for (const fit of order) {
    const printed = fit.whole >= rules.cardWhole && fit.points >= rules.cardPoints;
    if (fit.distinct < rules.maybe && !printed) continue;
    if (chosen.some((box) => overlap(box, fit.crop).contained > 0.64)) continue;
    chosen.push(verdict(fit, order, prints));
  }
  return chosen.sort((a, b) => a.top - b.top || a.left - b.left).slice(0, 32);
}

// Find every library cover in a photo. A face comes back identified
// (`verifiedID`), with candidates to review, or as a printed card with neither.
export function locateCards(levels: Anchors[], covers: CoverIndex, scene: ImageData) {
  const fits: Fit[] = [];
  for (const [r, pairs] of collectVotes(levels, covers.prints, covers.buckets)) {
    const print = covers.prints[r];
    if (!print || pairs.length < rules.points) continue;
    for (const place of placements(pairs, print.anchors, scene)) {
      if (place.inliers < rules.points || !place.crop.corners) continue;
      fits.push({
        print: r,
        points: place.inliers,
        ...judge(scene, place, print, covers.weights[r]),
      });
    }
  }
  return choose(fits, covers.prints);
}

// Score placements already produced by the WASM matcher using the exact same rules.
export function judgePlacements(
  scene: { width: number; height: number; data: Uint8ClampedArray },
  found: readonly (Placement & { cover: number })[],
  prints: readonly Print[],
  weights: readonly (Float32Array | undefined)[],
): Crop[] {
  const fits: Fit[] = [];
  for (const place of found) {
    const print = prints[place.cover];
    if (!print || place.inliers < rules.points || !place.crop.corners) continue;
    fits.push({
      print: place.cover,
      points: place.inliers,
      ...judge(scene, place, print, weights[place.cover]),
    });
  }
  return choose(fits, [...prints]);
}
