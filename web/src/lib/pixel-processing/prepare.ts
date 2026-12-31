// Browser-only preparation around the pure processing core. Source buffers never persist.
import type { SourcePicture } from "../pixel-picture";
import { placement, type Fit, type Picture, type Square } from "../pixel-resample";
import { TRACE_OPACITY, type Trace } from "../pixel-trace";
import { applyMask } from "./mask";
import { cropBounds, subjectBounds } from "./fit";

/** Use the chosen crop before palette learning. Unadjusted imports retain their old high-resolution path. */
export function workingPicture(src: SourcePicture, fit: Fit, square: Square): Picture {
  const a = placement(src.picture, fit, square);
  const scale = Math.min(1, 256 / Math.max(a.sw, a.sh));
  const side = Math.min(256, Math.max(a.sw, a.sh));
  const width = Math.max(1, Math.round(fit === "stretch" ? side : a.sw * scale));
  const height = Math.max(1, Math.round(fit === "stretch" ? side : a.sh * scale));
  const image = document.createElement("canvas");
  image.width = width;
  image.height = height;
  const ctx = image.getContext("2d");
  if (!ctx) throw new Error("canvas unavailable");
  ctx.imageSmoothingQuality = "high";
  ctx.drawImage(src.image, a.sx, a.sy, a.sw, a.sh, 0, 0, width, height);
  return { width, height, data: ctx.getImageData(0, 0, width, height).data };
}

/** The trace follows the exact crop, subject bounds and padding of the accepted conversion. */
export function cutoutTrace(src: Picture, mask: Uint8Array, fit: boolean, padding: number): Trace {
  const masked = applyMask(src, mask),
    bounds = subjectBounds(masked);
  const cropped = fit && bounds ? cropBounds(masked, bounds) : masked;
  const inset = fit ? padding : 0;
  const image = document.createElement("canvas");
  image.width = cropped.width;
  image.height = cropped.height;
  const ctx = image.getContext("2d");
  if (!ctx) throw new Error("canvas unavailable");
  ctx.putImageData(
    new ImageData(new Uint8ClampedArray(cropped.data), cropped.width, cropped.height),
    0,
    0,
  );
  const area = placement(cropped, "contain", undefined, 16 - inset * 2);
  return {
    image,
    area: { ...area, ox: area.ox + inset, oy: area.oy + inset },
    opacity: TRACE_OPACITY,
    shown: true,
  };
}
