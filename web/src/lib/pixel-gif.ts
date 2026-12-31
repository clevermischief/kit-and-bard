// Moving icons from animated GIFs. The server converts the GIF, so the window and
// fit are the same as for a still picture and the shrinking is the same; the parent chooses
// the frames. There is no frame limit, only a file size limit.
import { record } from "./api";
import type { BuilderIconConvertRequest, BuilderSavedIcon } from "./api/types.gen";
import { BuilderError, call } from "./builder";
import { ICON_SIDE } from "./pixel-doc";
import { decodeSavedIcon, fileName } from "./pixel-lab";
import type { SourcePicture } from "./pixel-picture";
import { clampSquare, type Fit, type Square } from "./pixel-resample";

/** As the server allows (icons.MaxGIFBytes). */
export const MAX_GIF_BYTES = 256 * 1024;

/** A moving icon: its 16×16 GIF and what it holds. */
export interface MovingIcon {
  readonly gif: Uint8Array;
  readonly frames: number;
  readonly durationMs: number;
}

/** Which source frames to keep: From to To, counted from 1, every Every-th of them. */
export interface FrameChoice {
  from: number;
  to: number;
  every: number;
}

/** A delay as browsers show it, in hundredths of a second: under 2 counts as 10. */
export const shownDelay = (d: number): number => (d >= 2 ? d : 10);

/** When frame n (from 1) starts, in milliseconds. */
export function frameStart(delays: readonly number[], n: number): number {
  return delays.slice(0, n - 1).reduce((sum, d) => sum + shownDelay(d) * 10, 0);
}

/** The frames a choice keeps and how long they last, before repeated frames merge. */
export function chosen(
  delays: readonly number[],
  c: FrameChoice,
): { frames: number; durationMs: number } {
  const range = delays.slice(c.from - 1, c.to);
  return {
    frames: Math.floor((range.length - 1) / c.every) + 1,
    durationMs: range.reduce((sum, d) => sum + shownDelay(d) * 10, 0),
  };
}

/** A choice kept within the GIF's frames. */
export function tidyChoice(frames: number, c: FrameChoice): FrameChoice {
  const whole = (v: number, lo: number, hi: number) =>
    Math.min(hi, Math.max(lo, Math.round(Number.isFinite(v) ? v : lo)));
  const from = whole(c.from, 1, frames);
  return { from, to: whole(c.to, from, frames), every: whole(c.every, 1, frames) };
}

/** Standard base64 of a file, without building a string a byte at a time. */
export function blobBase64(blob: Blob): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(String(reader.result).replace(/^data:[^,]*,/, ""));
    reader.onerror = () => reject(new BuilderError("picture_unreadable"));
    reader.readAsDataURL(blob);
  });
}

/** The request for the server: the window back in the file's own pixels. */
export function convertRequest(
  data: string,
  src: SourcePicture,
  fit: Fit,
  square: Square,
  c: FrameChoice,
): BuilderIconConvertRequest {
  const s = clampSquare(src.picture, square),
    k = src.scale;
  const box =
    fit === "box"
      ? {
          x: Math.round(s.x * k),
          y: Math.round(s.y * k),
          size: Math.max(1, Math.round(s.size * k)),
        }
      : { x: 0, y: 0, size: 0 };
  return { data, fit, ...box, from: c.from, to: c.to, every: c.every };
}

/** Converts on the server; a newer call aborts an older one through signal. */
export async function convertGif(
  request: BuilderIconConvertRequest,
  signal?: AbortSignal,
): Promise<MovingIcon> {
  const response = await fetch("/api/v1/builder/icons/convert", {
    method: "POST",
    credentials: "same-origin",
    cache: "no-store",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(request),
    ...(signal ? { signal } : {}),
  });
  if (!response.ok) {
    let code = "request_failed";
    try {
      const row = record(await response.json());
      if (typeof row["error"] === "string") code = row["error"];
    } catch {
      /* keep the generic code */
    }
    throw new BuilderError(code);
  }
  const gif = new Uint8Array(await response.arrayBuffer());
  const frames = Number(response.headers.get("X-Frames")),
    durationMs = Number(response.headers.get("X-Duration-Ms"));
  if (
    gif.length > MAX_GIF_BYTES ||
    !Number.isSafeInteger(frames) ||
    frames < 1 ||
    !Number.isSafeInteger(durationMs) ||
    durationMs < 0
  ) {
    throw new BuilderError("request_failed");
  }
  return { gif, frames, durationMs };
}

const gifBlob = (gif: Uint8Array) => new Blob([gif.slice()], { type: "image/gif" });

/** The first frame of a moving icon, as a browser draws it. */
export async function firstFrame(gif: Uint8Array): Promise<Uint8ClampedArray> {
  const bitmap = await createImageBitmap(gifBlob(gif));
  try {
    const canvas = document.createElement("canvas");
    canvas.width = ICON_SIDE;
    canvas.height = ICON_SIDE;
    const ctx = canvas.getContext("2d", { willReadFrequently: true });
    if (!ctx || bitmap.width !== ICON_SIDE || bitmap.height !== ICON_SIDE)
      throw new BuilderError("request_failed");
    ctx.drawImage(bitmap, 0, 0);
    return ctx.getImageData(0, 0, ICON_SIDE, ICON_SIDE).data;
  } finally {
    bitmap.close();
  }
}

/** An address for showing the moving icon; revoke it when it is no longer shown. */
export const gifURL = (gif: Uint8Array): string => URL.createObjectURL(gifBlob(gif));

/** Saves the moving icon in the account's uploads, or finds it there already. */
export async function saveGif(gif: Uint8Array, name: string): Promise<BuilderSavedIcon> {
  const body: Record<string, string> = { format: "gif", data: await blobBase64(gifBlob(gif)) };
  if (name) body["name"] = name;
  return decodeSavedIcon(await call("/api/v1/builder/icons", "POST", body));
}

/** Downloads the moving icon, to serve it yourself as a web icon. */
export function downloadGif(gif: Uint8Array, name: string): void {
  const url = gifURL(gif);
  const a = document.createElement("a");
  a.href = url;
  a.download = fileName(name).replace(/\.png$/, ".gif");
  a.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}

/** Seconds to one decimal place, for messages. */
export const seconds = (ms: number): number => Math.round(ms / 100) / 10;
