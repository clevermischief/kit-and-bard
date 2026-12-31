import { GRID, signature } from "./match";

export interface Point {
  x: number;
  y: number;
}
export interface Crop {
  // The library card this face was identified as.
  verifiedID?: string;
  // Library cards to offer in review when the picture is close but not conclusive.
  candidates?: string[];
  // The cover picture this face was placed with, so the live view can follow it,
  // and how strongly the picture agreed.
  via?: string;
  evidence?: { points: number; whole: number; distinct: number };
  corners?: Point[];
  left: number;
  top: number;
  right: number;
  bottom: number;
}
export const fullFace: Crop = { left: 0, top: 0, right: 100, bottom: 100 };

// The artwork worker caps the long edge even when the original photo is larger.
export function artworkScale(image: { width: number; height: number }) {
  return Math.min(1, 1280 / Math.max(image.width, image.height));
}

export function canvas(width: number, height: number) {
  const el = document.createElement("canvas");
  el.width = Math.max(1, Math.round(width));
  el.height = Math.max(1, Math.round(height));
  const ctx = el.getContext("2d", { willReadFrequently: true });
  if (!ctx) throw new Error("canvas_unavailable");
  ctx.imageSmoothingQuality = "high";
  return ctx;
}

export async function openPhoto(file: Blob): Promise<HTMLCanvasElement> {
  if (!file.size || file.size > 10 * 1024 * 1024) throw new Error("invalid_photo");
  const image = await createImageBitmap(file, { imageOrientation: "from-image" });
  try {
    const scale = Math.min(1, 2400 / Math.max(image.width, image.height));
    const ctx = canvas(image.width * scale, image.height * scale);
    ctx.drawImage(image, 0, 0, ctx.canvas.width, ctx.canvas.height);
    return ctx.canvas;
  } finally {
    image.close();
  }
}

function straighten(image: HTMLCanvasElement, points: Point[]) {
  const [tl, tr, br, bl] = points.map((p) => ({
    x: (image.width * p.x) / 100,
    y: (image.height * p.y) / 100,
  }));
  if (!tl || !tr || !br || !bl) return null;
  const u = { x: (tr.x - tl.x + br.x - bl.x) / 2, y: (tr.y - tl.y + br.y - bl.y) / 2 };
  const v = { x: (bl.x - tl.x + br.x - tr.x) / 2, y: (bl.y - tl.y + br.y - tr.y) / 2 };
  const w = Math.hypot(u.x, u.y),
    h = Math.hypot(v.x, v.y),
    det = u.x * v.y - u.y * v.x;
  if (det < 0.8 * w * h || w < 8 || h < 8) return null;
  const scale = Math.min(1, 1100 / Math.max(w, h)),
    ctx = canvas(w * scale, h * scale);
  const a = (ctx.canvas.width * v.y) / det,
    b = (-ctx.canvas.height * u.y) / det;
  const c = (-ctx.canvas.width * v.x) / det,
    d = (ctx.canvas.height * u.x) / det;
  ctx.setTransform(a, b, c, d, -a * tl.x - c * tl.y, -b * tl.x - d * tl.y);
  ctx.drawImage(image, 0, 0);
  return ctx.canvas;
}

export function cropPhoto(image: HTMLCanvasElement, crop: Crop) {
  const aligned = crop.corners && straighten(image, crop.corners);
  if (aligned) return aligned;
  const x = (image.width * crop.left) / 100,
    y = (image.height * crop.top) / 100;
  const width = (image.width * (crop.right - crop.left)) / 100;
  const height = (image.height * (crop.bottom - crop.top)) / 100;
  const scale = Math.min(1, 1100 / Math.max(width, height));
  const ctx = canvas(width * scale, height * scale);
  ctx.drawImage(image, x, y, width, height, 0, 0, ctx.canvas.width, ctx.canvas.height);
  return ctx.canvas;
}

export function hasPrintedDetail(face: HTMLCanvasElement) {
  const ctx = canvas(100, 100);
  ctx.drawImage(face, 0, 0, 100, 100);
  const { data } = ctx.getImageData(0, 0, 100, 100);
  let found = 0;
  for (let y = 12; y < 88; y++)
    for (let x = 12; x < 88; x++) {
      const i = (y * 100 + x) * 4;
      let delta = 0;
      for (let c = 0; c < 3; c++)
        delta +=
          Math.abs((data[i + c] ?? 0) - (data[i + 4 + c] ?? 0)) +
          Math.abs((data[i + c] ?? 0) - (data[i + 400 + c] ?? 0));
      if (delta > 72 && ++found >= 24) return true;
    }
  return false;
}

export function features(image: HTMLCanvasElement | ImageBitmap) {
  const ctx = canvas(GRID, GRID);
  ctx.drawImage(image, 0, 0, GRID, GRID);
  return signature(ctx.getImageData(0, 0, GRID, GRID).data);
}
