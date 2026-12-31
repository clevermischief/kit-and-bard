// A file kept in Studio files, made to fit a card on the server: keeping a big file
// with its progress, asking how the server would lay it out, and the addresses a parent
// hears it from. The server cuts, converts and speeds up; the file itself is never changed.
import { record } from "./api";
import type { BuilderKeptPiece, BuilderKeptPlan, StudioMediaItem } from "./api/types.gen";
import { BuilderError, call, integer, list, text } from "./builder";
import type { CopiedTitle } from "./builder-copies.svelte";
import type { CopyLayout } from "./copies";
import { COPY_LAYOUTS } from "./copies";
import { decodeItem, keptType } from "./studio-media";

const MAX = Number.MAX_SAFE_INTEGER;
const READ_LENGTH = 4000; // ms to wait for the browser to read a file's length

function seconds(value: unknown): number {
  if (typeof value !== "number" || !Number.isFinite(value) || value < 0 || value > 1e9)
    throw new Error("invalid_response");
  return value;
}

function decodePiece(value: unknown): BuilderKeptPiece {
  const row = record(value),
    id = text(row["id"], 128);
  if (!/^[A-Za-z0-9._~-]+$/.test(id)) throw new Error("invalid_response");
  return {
    id,
    number: integer(row["number"], 1, 2000),
    title: text(row["title"], 500),
    parts: list(row["parts"], 2000, (v) => integer(v, 1, 100000)),
    of_part: list(row["of_part"], 2, (v) => integer(v, 1, 2000)),
    start: seconds(row["start"]),
    seconds: seconds(row["seconds"]),
    plays: seconds(row["plays"]),
    bytes: integer(row["bytes"], 0, MAX),
  };
}

export function decodeKeptPlan(value: unknown): BuilderKeptPlan {
  const row = record(value);
  return {
    name: text(row["name"], 1020),
    seconds: seconds(row["seconds"]),
    bytes: integer(row["bytes"], 0, MAX),
    layout: text(row["layout"], 10, COPY_LAYOUTS),
    tempo: integer(row["tempo"], 100, 125),
    chapters: integer(row["chapters"], 0, 2000),
    pieces: list(row["pieces"], 2000, decodePiece),
  };
}

/** How the server would cut a kept file, at a speed in hundredths of the recorded one: at
 *  its own chapter marks (parts), into the fewest chapters that fit (whole), or into
 *  chapters of about target seconds of listening (chunks). */
export async function getKeptPlan(
  media: number,
  layout: CopyLayout,
  target: number,
  tempo: number,
): Promise<BuilderKeptPlan> {
  const query = new URLSearchParams({ layout, tempo: String(tempo) });
  if (layout === "chunks") query.set("target", String(target));
  return decodeKeptPlan(
    await call(`/api/v1/builder/kept/${media}/plan?${query.toString()}`, "GET"),
  );
}

/** Where a short sample of a kept file plays from, as a piece made at that speed sounds. */
export function sampleAddress(media: number, at: number, tempo: number): string {
  return `/api/v1/builder/kept/${media}/sample?at=${Math.max(0, Math.floor(at))}&tempo=${tempo}`;
}

/** Where a stretch of the kept file itself plays from, as the parent recorded it. */
export function originalAddress(media: number, from: number, to: number): string {
  const stretch = to > from ? `#t=${from.toFixed(1)},${to.toFixed(1)}` : "";
  return `/api/v1/studio/media/${media}/file${stretch}`;
}

/** Keeps an audio file in Studio files, telling how far it has got. The server's code is
 *  thrown: media_full when there is no room, media_off when files are not kept. */
export function keepAudio(
  file: File,
  progress: (fraction: number) => void,
  signal?: AbortSignal,
): Promise<StudioMediaItem> {
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.open("POST", `/api/v1/studio/media?kind=audio&name=${encodeURIComponent(file.name)}`);
    xhr.setRequestHeader("Content-Type", keptType("audio", file.name, file.type));
    xhr.upload.onprogress = (event) => {
      if (event.lengthComputable && event.total > 0) progress(event.loaded / event.total);
    };
    xhr.onload = () => {
      try {
        const body: unknown = JSON.parse(xhr.responseText);
        if (xhr.status >= 200 && xhr.status < 300) return resolve(decodeItem(body));
        const code = record(body)["error"];
        reject(new BuilderError(typeof code === "string" ? code : "request_failed"));
      } catch {
        reject(new BuilderError("request_failed"));
      }
    };
    xhr.onerror = () => reject(new BuilderError("request_failed"));
    xhr.onabort = () => reject(new BuilderError("upload_cancelled"));
    signal?.addEventListener("abort", () => xhr.abort(), { once: true });
    xhr.send(file);
  });
}

/** A file's length in seconds as the browser reads it from the file's start, or null when
 *  it cannot: a format it does not play, or a file that does not say. */
export function localSeconds(file: Blob): Promise<number | null> {
  return new Promise((resolve) => {
    const audio = new Audio(),
      url = URL.createObjectURL(file);
    const done = (value: number | null) => {
      clearTimeout(timer);
      audio.removeAttribute("src");
      URL.revokeObjectURL(url);
      resolve(value);
    };
    const timer = setTimeout(() => done(null), READ_LENGTH);
    audio.preload = "metadata";
    audio.onloadedmetadata = () =>
      done(Number.isFinite(audio.duration) && audio.duration > 0 ? audio.duration : null);
    audio.onerror = () => done(null);
    audio.src = url;
  });
}

/** The chapters a kept file's plan makes, as the title the server is asked to make:
 *  one chapter of one track for each piece, named in order by titles. */
export function madeTitle(
  plan: BuilderKeptPlan,
  media: number,
  how: { layout: CopyLayout; target: number; loudnorm: boolean },
  titles: string[],
): CopiedTitle {
  return {
    service: 0,
    item: "",
    layout: how.layout,
    target: how.target,
    loudnorm: how.loudnorm,
    kept: { media, name: plan.name, tempo: plan.tempo },
    chapters: plan.pieces.map((piece, i) => {
      const track = {
        title: titles[i] ?? "",
        piece: {
          id: piece.id,
          number: piece.number,
          title: "",
          parts: [],
          of_part: [],
          start: piece.start,
          seconds: piece.plays,
          bytes: piece.bytes,
        },
      };
      return { title: track.title, tracks: [track] };
    }),
  };
}
