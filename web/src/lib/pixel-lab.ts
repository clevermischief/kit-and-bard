// Pixel Lab's server calls and browser helpers: saving an icon to the
// account, reading an existing icon's pixels to start from, and downloading the drawing.
import { record } from "./api";
import type { BuilderSavedIcon } from "./api/types.gen";
import { call } from "./builder";
import { ICON_SIDE } from "./pixel-doc";
import { shrink } from "./pixel-resample";

const NAME_MAX = 60;

export function decodeSavedIcon(value: unknown): BuilderSavedIcon {
  const row = record(value);
  const text = (v: unknown, max: number) => {
    if (typeof v !== "string" || v.length > max) throw new Error("invalid_response");
    return v;
  };
  const size = (v: unknown) => {
    if (typeof v !== "number" || !Number.isInteger(v) || v < 0 || v > 64)
      throw new Error("invalid_response");
    return v;
  };
  const ref = text(row["ref"], 200),
    mediaID = text(row["media_id"], 128),
    image = text(row["image_url"], 300);
  if (
    ref !== `yoto:#${mediaID}` ||
    !/^[A-Za-z0-9_-]{1,128}$/.test(mediaID) ||
    (image !== "" && !image.startsWith("/api/v1/artwork/"))
  ) {
    throw new Error("invalid_response");
  }
  return {
    ref,
    media_id: mediaID,
    image_url: image,
    reused: row["reused"] === true,
    width: size(row["width"]),
    height: size(row["height"]),
    frames: size(row["frames"]),
  };
}

/** Standard base64 of the pixels, as the server takes them. */
export function pixelsBase64(px: Uint8ClampedArray | Uint8Array): string {
  let binary = "";
  for (const byte of px) binary += String.fromCharCode(byte);
  return btoa(binary);
}

/** Tidies spaces as the server does; undefined when the name is too long. */
export function tidyName(raw: string): string | undefined {
  const name = raw.trim().split(/\s+/).filter(Boolean).join(" ");
  return [...name].length <= NAME_MAX ? name : undefined;
}

/** Saves the drawing in the account's uploads, or finds it there already. */
export async function saveIcon(px: Uint8ClampedArray, name: string): Promise<BuilderSavedIcon> {
  const body: Record<string, string> = { format: "rgba", data: pixelsBase64(px) };
  if (name) body["name"] = name;
  return decodeSavedIcon(await call("/api/v1/builder/icons", "POST", body));
}

export interface StartingIcon {
  px: Uint8ClampedArray;
  /** Set when the icon was not 16×16 or moved: only a shrunk first frame was copied. */
  changed: boolean;
}

/**
 * The pixels of an icon on this server (an artwork address), to edit a copy. A browser draws
 * only the first frame of a GIF; an icon of another size is shrunk to fit.
 */
export async function iconPixels(url: string, frames: number): Promise<StartingIcon> {
  if (!url.startsWith("/api/v1/artwork/")) throw new Error("not_local");
  const image = new Image();
  image.src = url;
  await image.decode();
  const { naturalWidth: width, naturalHeight: height } = image;
  const canvas = document.createElement("canvas");
  canvas.width = width;
  canvas.height = height;
  const ctx = canvas.getContext("2d", { willReadFrequently: true });
  if (!ctx || width < 1 || height < 1) throw new Error("not_image");
  ctx.drawImage(image, 0, 0);
  const data = ctx.getImageData(0, 0, width, height).data;
  const square = width === ICON_SIDE && height === ICON_SIDE;
  return {
    px: square ? data : shrink({ width, height, data }, "contain"),
    changed: !square || frames > 1,
  };
}

/** A file name from the icon's name, safe on every system. */
export function fileName(name: string): string {
  const base = name
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "")
    .slice(0, 40);
  return `${base || "icon"}.png`;
}

/** Downloads the drawing as a 16×16 PNG, to serve as a web icon elsewhere. */
export function downloadPng(px: Uint8ClampedArray, name: string): void {
  const canvas = document.createElement("canvas");
  canvas.width = ICON_SIDE;
  canvas.height = ICON_SIDE;
  canvas
    .getContext("2d")
    ?.putImageData(new ImageData(new Uint8ClampedArray(px), ICON_SIDE, ICON_SIDE), 0, 0);
  canvas.toBlob((blob) => {
    if (!blob) return;
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = fileName(name);
    a.click();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
  }, "image/png");
}
