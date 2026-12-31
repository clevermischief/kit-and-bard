// Covers kept on this server: the finished picture, how it was made and the picture
// behind it. A cover goes to Yoto only when the card is made or updated.
import type { BuilderCoverDesign, BuilderCoverSeries, BuilderKeptCover } from "./api/types.gen";
import { record } from "./api";
import { BuilderError, call } from "./builder";
import { COVER_HEIGHT, COVER_WIDTH, type Background } from "./cover-design";
import { BACKING, CoverPicture, drawDesign, newSheet } from "./cover-draw";
import { readDesign, writeLayer, type CoverSource, type Layer } from "./cover-layers";
import { loadFonts, readMark, readText, type CoverMark, type CoverText } from "./cover-words";
import { blobBase64 } from "./pixel-gif";
import { pictureKind, readPicture } from "./pixel-picture";

const KEPT = /^kept:([1-9][0-9]{0,15})$/;
const MAX_PICTURE_BYTES = 4 << 20,
  MAX_IMAGE_BYTES = 2 << 20; // the server's limits

/** Whether a draft's cover is one kept here. */
export const isKeptCover = (cover: string): boolean => KEPT.test(cover);

/** A kept cover's picture on this server, or "". */
export function keptCoverImage(cover: string): string {
  const id = KEPT.exec(cover)?.[1];
  return id ? `/api/v1/builder/covers/${id}/image` : "";
}

/** A cover being made: the pictures, backmost first, what is behind them, and the words and series mark on it. */
export interface CoverWork {
  readonly layers: readonly Layer[];
  readonly background: Background;
  readonly texts: readonly CoverText[];
  readonly mark: CoverMark | undefined;
}

function decodeDesign(value: unknown): BuilderCoverDesign {
  const row = record(value),
    background = record(row["background"]),
    pictures = row["pictures"],
    texts = row["texts"];
  if (!Array.isArray(pictures) || !Array.isArray(texts)) throw new Error("invalid_response");
  const design: BuilderCoverDesign = {
    version: Number(row["version"]),
    background: { kind: String(background["kind"]), colour: String(background["colour"]) },
    pictures: pictures.map((item: unknown) => {
      const picture = record(item);
      return {
        picture: String(picture["picture"]),
        x: Number(picture["x"]),
        y: Number(picture["y"]),
        width: Number(picture["width"]),
        turn: Number(picture["turn"]),
        flip: picture["flip"] === true,
        crop_x: Number(picture["crop_x"]),
        crop_y: Number(picture["crop_y"]),
        crop_width: Number(picture["crop_width"]),
        crop_height: Number(picture["crop_height"]),
        shape: String(picture["shape"]),
      };
    }),
    texts: texts.map((item: unknown) => {
      const t = record(item);
      return readText({
        text: String(t["text"]),
        x: Number(t["x"]),
        y: Number(t["y"]),
        size: Number(t["size"]),
        font: String(t["font"]),
        colour: String(t["colour"]),
        effect: String(t["effect"]),
      });
    }),
  };
  if (row["mark"] !== undefined) {
    const mark = record(row["mark"]);
    design.mark = readMark({ ...decodeLook(mark), number: String(mark["number"]) });
  }
  readDesign(design); // refuses one this editor could not open
  return design;
}

const decodeLook = (row: Record<string, unknown>): BuilderCoverSeries => ({
  name: String(row["name"]),
  kind: String(row["kind"]),
  at: String(row["at"]),
  colour: String(row["colour"]),
  font: String(row["font"]),
});

/** How each series was last marked, last used first. */
export async function getSeries(): Promise<BuilderCoverSeries[]> {
  const list = record(await call("/api/v1/builder/cover-series", "GET"))["series"];
  if (!Array.isArray(list)) throw new Error("invalid_response");
  return list.map((item: unknown) => decodeLook(record(item)));
}

export function decodeKeptCover(value: unknown): BuilderKeptCover {
  const row = record(value),
    cover = row["cover"],
    image = row["image"];
  if (typeof cover !== "string" || !isKeptCover(cover) || image !== keptCoverImage(cover))
    throw new Error("invalid_response");
  return { cover, image: keptCoverImage(cover), design: decodeDesign(row["design"]) };
}

/** Reads a picture for a cover; a BuilderError says why it cannot be used. */
export async function readSource(blob: Blob): Promise<CoverSource> {
  const read = await readPicture(blob, ""),
    kind = pictureKind(new Uint8Array(await blob.slice(0, 16).arrayBuffer()));
  const asItIs = read.scale === 1 && blob.size <= MAX_PICTURE_BYTES && kind !== "gif";
  return { picture: new CoverPicture(read.image), blob: asItIs ? blob : await smaller(read.image) };
}

// smaller is a large or moving picture as one this server keeps. WebP keeps what is
// see-through; Safari cannot write it and answers a PNG, which may be too big for a photo.
async function smaller(image: HTMLCanvasElement): Promise<Blob> {
  const blob = await encode(image, "image/webp");
  if (blob.size <= MAX_PICTURE_BYTES) return blob;
  const [flat, g] = newSheet(image.width, image.height);
  g.fillStyle = BACKING;
  g.fillRect(0, 0, flat.width, flat.height);
  g.drawImage(image, 0, 0);
  return encode(flat, "image/jpeg");
}

async function encode(canvas: HTMLCanvasElement, type: string): Promise<Blob> {
  const blob = await new Promise<Blob | null>((resolve) => canvas.toBlob(resolve, type, 0.9));
  if (!blob) throw new BuilderError("picture_unreadable");
  return blob;
}

/** Draws the finished cover and keeps it here with its design. Nothing goes to Yoto yet. */
export async function keepCover(work: CoverWork): Promise<BuilderKeptCover> {
  const { layers, background, mark } = work,
    [canvas, g] = newSheet(COVER_WIDTH, COVER_HEIGHT);
  const texts = work.texts.filter((text) => text.text.trim() !== "");
  await loadFonts(texts, mark);
  drawDesign(g, { ...work, texts });
  const image = await encode(canvas, "image/jpeg");
  if (image.size > MAX_IMAGE_BYTES) throw new BuilderError("cover_invalid");
  const pictures: BuilderCoverDesign["pictures"] = [];
  for (const layer of layers)
    pictures.push(
      writeLayer(layer, (layer.source.digest ??= await keepPicture(layer.source.blob))),
    );
  const design: BuilderCoverDesign = {
    version: 1,
    background: { ...background },
    pictures,
    texts: texts.map((text) => ({ ...text })),
    ...(mark ? { mark: { ...mark } } : {}),
  };
  return decodeKeptCover(
    await call("/api/v1/builder/covers", "POST", { design, image: await blobBase64(image) }),
  );
}

async function keepPicture(blob: Blob): Promise<string> {
  const digest = record(
    await call("/api/v1/builder/cover-pictures", "POST", { data: await blobBase64(blob) }),
  )["picture"];
  if (typeof digest !== "string" || !/^[0-9a-f]{64}$/.test(digest))
    throw new Error("invalid_response");
  return digest;
}

/** Opens a kept cover to change it. */
export async function openCover(cover: string): Promise<CoverWork> {
  const id = KEPT.exec(cover)?.[1];
  if (!id) throw new BuilderError("cover_not_found");
  const { design } = decodeKeptCover(await call(`/api/v1/builder/covers/${id}`, "GET")),
    { background, pictures } = readDesign(design);
  // The same picture used twice is read once.
  const sources = new Map<string, Promise<CoverSource>>();
  for (const { picture } of pictures)
    if (!sources.has(picture)) sources.set(picture, keptSource(picture));
  const layers = await Promise.all(
    pictures.map(async ({ picture, ...look }) => ({
      ...look,
      source: await (sources.get(picture) ?? keptSource(picture)),
    })),
  );
  return {
    layers,
    background,
    texts: design.texts.map(readText),
    mark: design.mark ? readMark(design.mark) : undefined,
  };
}

async function keptSource(digest: string): Promise<CoverSource> {
  const response = await fetch(`/api/v1/builder/cover-pictures/${digest}`, {
    credentials: "same-origin",
  });
  if (!response.ok) throw new BuilderError("cover_not_found");
  const blob = await response.blob();
  return { picture: new CoverPicture((await readPicture(blob, "")).image), blob, digest };
}
