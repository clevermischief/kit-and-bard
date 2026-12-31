// Pictures to make an icon from: a file, a drop, a paste, or a web address the server
// fetches. A picture is held in memory only. One larger than 2048 pixels on its long side is
// first drawn at that size, so a phone does not run out of memory; the square window is in
// the pixels of the picture as drawn.
import { record } from "./api";
import { BuilderError } from "./builder";
import { clampSquare, type Picture, type Square } from "./pixel-resample";

/** As the server's fetch allows. */
export const MAX_PICTURE_BYTES = 10 * 1024 * 1024;
export const PICTURE_ACCEPT = "image/png,image/jpeg,image/gif,image/webp";
const MAX_SIDE = 2048;
const NAME_MAX = 60;

export type PictureKind = "png" | "jpeg" | "gif" | "webp";

export interface SourcePicture {
  readonly picture: Picture;
  /** The picture drawn, for the trace underlay. */
  readonly image: HTMLCanvasElement;
  /** More than one for a moving GIF, which the server can convert whole. */
  readonly frames: number;
  /** A GIF's delay per frame, in hundredths of a second as written; empty otherwise. */
  readonly delays: readonly number[];
  /** The file as given, for the server's GIF conversion. */
  readonly blob: Blob;
  /** The file's own pixels per pixel of `picture`: more than 1 when it was drawn smaller. */
  readonly scale: number;
  readonly name: string;
}

/** The kind of picture from its first bytes, whatever its name or stated type says. */
export function pictureKind(b: Uint8Array): PictureKind | undefined {
  const at = (i: number, text: string) => [...text].every((c, j) => b[i + j] === c.charCodeAt(0));
  if (b[0] === 0x89 && at(1, "PNG\r\n\x1a\n")) return "png";
  if (b[0] === 0xff && b[1] === 0xd8 && b[2] === 0xff) return "jpeg";
  if (at(0, "GIF87a") || at(0, "GIF89a")) return "gif";
  if (at(0, "RIFF") && at(8, "WEBP")) return "webp";
  return undefined;
}

/**
 * Each frame's delay in a GIF, in hundredths of a second as written, from its block headers
 * without decoding any frame; the frames read before any damage. Go's ScanGIF reads the same.
 */
export function gifDelays(b: Uint8Array): number[] {
  let i = 13 + colourTable(b[10] ?? 0),
    delay = 0;
  const delays: number[] = [];
  const blocks = () => {
    while (i < b.length && b[i] !== 0) i += (b[i] ?? 0) + 1;
    i++;
  };
  while (i < b.length) {
    const kind = b[i];
    if (kind === 0x21) {
      if (b[i + 1] === 0xf9 && b[i + 2] === 4 && i + 7 < b.length)
        delay = (b[i + 4] ?? 0) | ((b[i + 5] ?? 0) << 8);
      i += 2;
      blocks();
    } else if (kind === 0x2c) {
      i += 10 + colourTable(b[i + 9] ?? 0) + 1;
      blocks();
      if (i <= b.length) delays.push(delay);
      delay = 0;
    } else break;
  }
  return delays;
}

/** How many frames a GIF holds; those read before any damage. */
export const gifFrames = (b: Uint8Array): number => gifDelays(b).length;

const colourTable = (flags: number) => (flags & 0x80 ? 3 * 2 ** ((flags & 7) + 1) : 0);

/** A name to start from: a file's name without its extension, or nothing for "image.png". */
export function pictureName(raw: string): string {
  let base = raw.split(/[\\/]/).pop() ?? "";
  try {
    base = decodeURIComponent(base);
  } catch {
    /* keep it as it is */
  }
  base = base
    .replace(/\.[a-z0-9]{2,5}$/i, "")
    .replace(/[_-]+/g, " ")
    .trim()
    .split(/\s+/)
    .join(" ");
  return /^image$/i.test(base) ? "" : [...base].slice(0, NAME_MAX).join("");
}

/** Reads a picture the parent gave; BuilderError picture_too_large, picture_not_image or picture_unreadable. */
export async function readPicture(blob: Blob, name: string): Promise<SourcePicture> {
  if (blob.size > MAX_PICTURE_BYTES) throw new BuilderError("picture_too_large");
  const bytes = new Uint8Array(await blob.arrayBuffer());
  const kind = pictureKind(bytes);
  if (!kind) throw new BuilderError("picture_not_image");
  let bitmap: ImageBitmap;
  try {
    bitmap = await createImageBitmap(blob);
  } catch {
    throw new BuilderError("picture_unreadable");
  }
  try {
    const scale = Math.min(1, MAX_SIDE / Math.max(bitmap.width, bitmap.height));
    const width = Math.max(1, Math.round(bitmap.width * scale)),
      height = Math.max(1, Math.round(bitmap.height * scale));
    const image = document.createElement("canvas");
    image.width = width;
    image.height = height;
    const ctx = image.getContext("2d", { willReadFrequently: true });
    if (!ctx) throw new BuilderError("picture_unreadable");
    ctx.imageSmoothingQuality = "high";
    ctx.drawImage(bitmap, 0, 0, width, height);
    const data = ctx.getImageData(0, 0, width, height).data;
    const delays = kind === "gif" ? gifDelays(bytes) : [];
    return {
      picture: { width, height, data },
      image,
      frames: Math.max(1, delays.length),
      delays,
      blob,
      scale: bitmap.width / width,
      name,
    };
  } finally {
    bitmap.close();
  }
}

/** The picture at a web address, fetched by this server (home-network addresses allowed). */
export async function fetchPicture(url: string): Promise<Blob> {
  const response = await fetch("/api/v1/builder/icons/fetch", {
    method: "POST",
    credentials: "same-origin",
    cache: "no-store",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ url }),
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
  return response.blob();
}

/** A web address in pasted or dropped text, if that is all the text is. */
export function pictureAddress(text: string): string | undefined {
  const line =
    text
      .trim()
      .split(/\r?\n/)
      .find((l) => l && !l.startsWith("#"))
      ?.trim() ?? "";
  return /^https?:\/\/\S+$/i.test(line) && line.length <= 2048 ? line : undefined;
}

/** A picture in a paste or a drop: a file, or a web address. */
export function pictureFrom(data: DataTransfer | null): File | string | undefined {
  if (!data) return undefined;
  const file = [...data.files].find((f) => f.type.startsWith("image/")) ?? data.files[0];
  if (file) return file;
  return pictureAddress(data.getData("text/uri-list") || data.getData("text/plain"));
}

/** Every picture pasted or dropped, or a lone web address. */
export function picturesFrom(data: DataTransfer | null): (File | string)[] {
  const files = data ? [...data.files].filter((f) => f.type.startsWith("image/")) : [],
    one = files.length ? undefined : pictureFrom(data);
  return one === undefined ? files : [one];
}

/** The square window moved and resized by steps, kept inside the picture and at least 16 pixels when it fits. */
export function nudgeSquare(
  src: Picture,
  square: Square,
  dx: number,
  dy: number,
  grow = 0,
): Square {
  const least = Math.min(16, src.width, src.height),
    most = Math.min(src.width, src.height);
  const size = Math.min(most, Math.max(least, Math.round(square.size + grow)));
  const x = Math.min(
    Math.max(0, Math.round(square.x + dx - (size - square.size) / 2)),
    src.width - size,
  );
  const y = Math.min(
    Math.max(0, Math.round(square.y + dy - (size - square.size) / 2)),
    src.height - size,
  );
  return clampSquare(src, { x, y, size });
}
