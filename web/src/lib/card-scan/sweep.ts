import { canvas, cropPhoto, features, type Crop } from "./photo";

// One card as the live view saw it: the straightened crop kept for review.
export interface LiveFace {
  box: Crop;
  sample: Float32Array;
  quality: number;
  face: HTMLCanvasElement;
}

export function observeFace(frame: HTMLCanvasElement, box: Crop): LiveFace | null {
  const face = cropPhoto(frame, box);
  const quality = captureQuality(face);
  if (!box.verifiedID && !quality.printed) return null;
  return { box, sample: features(face), face, quality: quality.score };
}

// Prefer a larger, sharper crop. Measure changes in local edge direction so
// a smooth gradient or a large white reflection contributes little detail.
function captureQuality(face: HTMLCanvasElement) {
  const ctx = canvas(80, 80);
  ctx.drawImage(face, 0, 0, 80, 80);
  const pixels = ctx.getImageData(0, 0, 80, 80).data;
  let detail = 0,
    printed = 0;
  for (let y = 6; y < 74; y++) {
    for (let x = 6; x < 74; x++) {
      const i = (80 * y + x) * 4;
      let edge = 0;
      for (let c = 0; c < 3; c++) {
        const center = pixels[i + c] ?? 0;
        edge += Math.abs(
          4 * center -
            (pixels[i + c - 4] ?? 0) -
            (pixels[i + c + 4] ?? 0) -
            (pixels[i + c - 320] ?? 0) -
            (pixels[i + c + 320] ?? 0),
        );
      }
      if (edge > 72) printed++;
      detail += Math.min(edge, 400);
    }
  }
  return {
    printed: printed >= 20,
    score: (Math.min(600, face.width, face.height) * detail) / (68 * 68),
  };
}
