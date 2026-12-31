import { durationText } from "./format";
// MYO builder: drafts, uploads straight to Yoto and making the cards. The browser PUTs
// each file to Yoto's presigned URL with only Content-Type; nothing is kept in the
// browser beyond the returned reference. The server validates and plans every draft.
import { record } from "./api";
import { isLocalArtwork } from "./artwork";
import type {
  AudioRef,
  Copy,
  BuilderDraftView,
  BuilderPart,
  BuilderPublished,
  BuilderStreamCheck,
  BuilderUpload,
  Draft,
  Item,
  Kept,
  Problem,
  Stream,
  Track,
} from "./api/types.gen";

export const MAX_ID = Number.MAX_SAFE_INTEGER;
export const UPLOAD_STATES = ["transcoding", "ready", "failed"] as const;

export class BuilderError extends Error {
  constructor(
    readonly code: string,
    readonly problems: Problem[] = [],
    readonly progress: unknown = null, // of a copy not ready yet (copies.ts)
  ) {
    super(code);
  }
}

export function integer(value: unknown, min: number, max: number): number {
  if (typeof value !== "number" || !Number.isSafeInteger(value) || value < min || value > max)
    throw new Error("invalid_response");
  return value;
}

function decimal(value: unknown): number {
  if (typeof value !== "number" || !Number.isFinite(value) || value < 0)
    throw new Error("invalid_response");
  return value;
}

export function flag(value: unknown): boolean {
  if (typeof value !== "boolean") throw new Error("invalid_response");
  return value;
}

export function text(value: unknown, max: number, allowed?: readonly string[]): string {
  if (typeof value !== "string" || value.length > max || (allowed && !allowed.includes(value)))
    throw new Error("invalid_response");
  return value;
}

export function list<T>(value: unknown, max: number, item: (value: unknown) => T): T[] {
  if (!Array.isArray(value) || value.length > max) throw new Error("invalid_response");
  return value.map(item);
}

export function decodeAudio(value: unknown): AudioRef {
  const row = record(value);
  return {
    sha256: text(row["sha256"], 128),
    format: text(row["format"], 16),
    duration: decimal(row["duration"]),
    file_size: integer(row["file_size"], 0, MAX_ID),
    loudnorm: flag(row["loudnorm"]),
    ...(row["channels"] === undefined ? {} : { channels: text(row["channels"], 8) }),
  };
}

function decodeStream(value: unknown): Stream {
  const row = record(value);
  return {
    url: text(row["url"], 2048),
    ...(row["format"] === undefined ? {} : { format: text(row["format"], 16) }),
  };
}

// decodeCopy reads a draft's place holder for a piece on its way: a connected title's,
// or one made from a file kept in Studio files, which names no title.
function decodeCopy(value: unknown): Copy {
  const row = record(value),
    ids = (v: unknown) => {
      const t = text(v, 128);
      if (!/^[A-Za-z0-9._~-]+$/.test(t)) throw new Error("invalid_response");
      return t;
    };
  // A piece made from a kept file names no title. Its file may since have been
  // deleted from Studio files, and then it names no file either.
  const made = row["item"] === "";
  const copy: Copy = {
    job: text(row["job"], 64),
    service: integer(row["service"], 0, MAX_ID),
    item: made ? "" : ids(row["item"]),
    piece: ids(row["piece"]),
    layout: text(row["layout"], 10),
    seconds: decimal(row["seconds"]),
  };
  if (row["target"] !== undefined) copy.target = integer(row["target"], 0, 86400);
  if (row["bytes"] !== undefined) copy.bytes = integer(row["bytes"], 0, MAX_ID);
  if (made) {
    if (row["media"] !== undefined) copy.media = integer(row["media"], 0, MAX_ID);
    if (row["name"] !== undefined) copy.name = text(row["name"], 1020);
    if (row["from"] !== undefined) copy.from = decimal(row["from"]);
    if (row["to"] !== undefined) copy.to = decimal(row["to"]);
    if (row["tempo"] !== undefined) copy.tempo = integer(row["tempo"], 100, 125);
  }
  return copy;
}

// decodeSource reads what a chapter and a track share: icons, loudness and the audio.
function decodeSource<T extends Track>(row: Record<string, unknown>, into: T): T {
  if (row["icon"] !== undefined) into.icon = text(row["icon"], 200);
  if (row["web_icon"] !== undefined) into.web_icon = text(row["web_icon"], 2048); // kept, or saving would drop it
  if (row["loudnorm"] !== undefined && row["loudnorm"] !== null)
    into.loudnorm = flag(row["loudnorm"]);
  if (row["audio"] !== undefined && row["audio"] !== null) into.audio = decodeAudio(row["audio"]);
  if (row["stream"] !== undefined && row["stream"] !== null)
    into.stream = decodeStream(row["stream"]);
  if (row["upload"] !== undefined) into.upload = text(row["upload"], 128);
  if (row["copy"] !== undefined && row["copy"] !== null) into.copy = decodeCopy(row["copy"]); // a piece on its way
  return into;
}

// decodeTrack is one track of a chapter with several.
function decodeTrack(value: unknown): Track {
  const row = record(value);
  const track: Track = decodeSource<Track>(row, { title: text(row["title"], 2000) });
  if (row["key"] !== undefined) track.key = text(row["key"], 128); // one the edited chapter has
  if (row["kept"] !== undefined && row["kept"] !== null) track.kept = decodeKept(row["kept"]);
  return track;
}

function decodeKept(value: unknown): Kept {
  const kept = record(value);
  return {
    tracks: integer(kept["tracks"], 0, 100000),
    seconds: decimal(kept["seconds"]),
    bytes: integer(kept["bytes"], 0, MAX_ID),
  };
}

function decodeItem(value: unknown): Item {
  const row = record(value);
  const item: Item = decodeSource(row, { title: text(row["title"], 2000) });
  if (row["label"] !== undefined) item.label = text(row["label"], 200);
  if (row["chapter"] !== undefined) item.chapter = text(row["chapter"], 128);
  if (row["kept"] !== undefined && row["kept"] !== null) item.kept = decodeKept(row["kept"]);
  if (row["track"] !== undefined) item.track = text(row["track"], 128);
  if (row["tracks"] !== undefined && row["tracks"] !== null)
    item.tracks = list(row["tracks"], 500, decodeTrack);
  return item;
}

export function decodeDraft(value: unknown): Draft {
  const row = record(value);
  const draft: Draft = {
    title: text(row["title"], 2000),
    loudnorm: flag(row["loudnorm"]),
    items: list(row["items"], 1000, decodeItem),
  };
  if (row["description"] !== undefined) draft.description = text(row["description"], 20000);
  if (row["cover"] !== undefined) draft.cover = text(row["cover"], 512); // a ready-made name or an own cover's address
  if (row["title_covers"] !== undefined)
    draft.title_covers = list(row["title_covers"], 100, (value) => {
      const c = record(value);
      return { title: text(c["title"], 2000), image: text(c["image"], 600) };
    });
  if (row["auto_add"] === true) draft.auto_add = true;
  return draft;
}

function decodeProblem(value: unknown): Problem {
  const row = record(value);
  const problem: Problem = { item: integer(row["item"], 0, 1000), code: text(row["code"], 40) };
  if (row["track"] !== undefined) problem.track = integer(row["track"], 0, 1000);
  return problem;
}

function decodePart(value: unknown): BuilderPart {
  const row = record(value);
  return {
    number: integer(row["number"], 1, 1000),
    of: integer(row["of"], 1, 1000),
    title: text(row["title"], 2000),
    items: integer(row["items"], 0, 1000),
    seconds: integer(row["seconds"], 0, MAX_ID),
    card_id: text(row["card_id"], 32),
  };
}

export function decodeDraftView(value: unknown): BuilderDraftView {
  const row = record(value);
  return {
    id: integer(row["id"], 1, MAX_ID),
    revision: integer(row["revision"], 1, MAX_ID),
    updated_at: integer(row["updated_at"], 0, MAX_ID),
    draft: decodeDraft(row["draft"]),
    plan: list(row["plan"], 1000, decodePart),
    problems: list(row["problems"], 5000, decodeProblem),
    icons: list(row["icons"] ?? [], 1000, (v) => {
      const icon = record(v),
        url = text(icon["url"], 200);
      if (!url.startsWith("/api/v1/artwork/")) throw new Error("invalid_response");
      return { icon: text(icon["icon"], 200), url };
    }),
    edit_card_id: text(row["edit_card_id"] ?? "", 32),
    cover_image: coverImage(row["cover_image"] ?? ""),
    card_cover: text(row["card_cover"] ?? "", 40),
    add_failed: text(row["add_failed"] ?? "", 40),
  };
}

// coverImage is a cover's picture on this server: one kept here or an artwork tile.
export function coverImage(value: unknown): string {
  const url = text(value, 200);
  if (url && !isLocalArtwork(url) && !/^\/api\/v1\/builder\/covers\/[0-9]+\/image$/.test(url))
    throw new Error("invalid_response");
  return url;
}

export function decodeUpload(value: unknown): BuilderUpload {
  const row = record(value);
  return {
    id: text(row["id"], 128),
    title: text(row["title"], 2000),
    state: text(row["state"], 20, UPLOAD_STATES),
    audio: row["audio"] === null || row["audio"] === undefined ? null : decodeAudio(row["audio"]),
    error: text(row["error"], 40),
  };
}

export const STREAM_STATES = ["up", "down", "not_audio", "unsupported"] as const;

// playerFormat is the format a checked stream puts on the card: mp3 or aac when it is up,
// else none, which leaves the legacy default.
export function playerFormat(check: BuilderStreamCheck): string | undefined {
  return check.status === "up" && (check.format === "mp3" || check.format === "aac")
    ? check.format
    : undefined;
}

export function decodeStreamCheck(value: unknown): BuilderStreamCheck {
  const row = record(value);
  const listen = text(row["listen_url"], 4096);
  if (listen !== "" && !/^https?:\/\//.test(listen)) throw new Error("invalid_response");
  return {
    status: text(row["status"], 20, STREAM_STATES),
    reason: text(row["reason"], 40),
    format: text(row["format"], 40),
    http_status: integer(row["http_status"], 0, 999),
    playlist: flag(row["playlist"]),
    home_network: flag(row["home_network"]),
    listen_url: listen,
    inline: flag(row["inline"]),
    checked_at: integer(row["checked_at"], 0, MAX_ID),
  };
}

// call keeps the server's error code and, for a draft that cannot be made, its problems.
export async function call(path: string, method: string, body?: unknown): Promise<unknown> {
  const response = await fetch(path, {
    method,
    credentials: "same-origin",
    cache: "no-store",
    ...(method === "GET"
      ? {}
      : { headers: { "Content-Type": "application/json" }, body: JSON.stringify(body ?? {}) }),
  });
  if (!response.ok) {
    let error = new BuilderError("request_failed");
    try {
      const row = record(await response.json());
      if (typeof row["error"] === "string")
        error = new BuilderError(
          row["error"],
          Array.isArray(row["problems"]) ? row["problems"].map(decodeProblem) : [],
          row["progress"],
        );
    } catch {
      /* keep the generic code */
    }
    throw error;
  }
  return response.status === 204 ? null : response.json();
}

export async function getDraft(id: number): Promise<BuilderDraftView> {
  return decodeDraftView(await call(`/api/v1/builder/drafts/${id}`, "GET"));
}
export async function createDraft(draft: Draft): Promise<BuilderDraftView> {
  return decodeDraftView(await call("/api/v1/builder/drafts", "POST", { revision: 0, draft }));
}
export async function saveDraft(
  id: number,
  revision: number,
  draft: Draft,
): Promise<BuilderDraftView> {
  return decodeDraftView(await call(`/api/v1/builder/drafts/${id}`, "PUT", { revision, draft }));
}
export async function deleteDraft(id: number, revision: number): Promise<void> {
  await call(`/api/v1/builder/drafts/${id}?revision=${revision}`, "DELETE");
}
export async function publishDraft(id: number, revision: number): Promise<BuilderPublished> {
  const row = record(await call(`/api/v1/builder/drafts/${id}/publish`, "POST", { revision }));
  return {
    draft: decodeDraftView(row["draft"]),
    cards: list(row["cards"], 1000, decodePart),
    finished: row["finished"] === true,
    library_sync_failed: row["library_sync_failed"] === true,
  };
}
export async function checkStream(url: string, fresh: boolean): Promise<BuilderStreamCheck> {
  return decodeStreamCheck(await call("/api/v1/builder/streams/check", "POST", { url, fresh }));
}
export async function getUpload(id: string): Promise<BuilderUpload> {
  return decodeUpload(await call(`/api/v1/builder/uploads/${encodeURIComponent(id)}`, "GET"));
}
export async function sendUpload(
  id: string,
  filename: string,
  loudnorm: boolean,
): Promise<BuilderUpload> {
  return decodeUpload(
    await call(`/api/v1/builder/uploads/${encodeURIComponent(id)}/sent`, "POST", {
      filename,
      loudnorm,
    }),
  );
}

// The audio types Yoto's transcoder takes, by extension, for files the browser leaves untyped.
const AUDIO_TYPES: Record<string, string> = {
  mp3: "audio/mpeg",
  m4a: "audio/mp4",
  m4b: "audio/mp4",
  aac: "audio/aac",
  wav: "audio/wav",
  ogg: "audio/ogg",
  opus: "audio/ogg",
  flac: "audio/flac",
};

export function audioType(file: { name: string; type: string }): string {
  if (file.type.startsWith("audio/")) return file.type;
  return AUDIO_TYPES[file.name.split(".").pop()?.toLowerCase() ?? ""] ?? "";
}

// Files sort by name with numbers in order, so "2" comes before "10".
export const byName = (a: { name: string }, b: { name: string }): number =>
  a.name.localeCompare(b.name, undefined, { numeric: true, sensitivity: "base" });

// fileStem is the name the page shows until the server sends the tidied title.
export const fileStem = (name: string): string => name.replace(/\.[^.]+$/, "");

// putFile sends one file to its presigned URL. Only Content-Type may be set; the URL
// carries its own authorisation. XMLHttpRequest reports upload progress, which fetch cannot.
export function putFile(
  url: string,
  file: Blob,
  type: string,
  progress: (fraction: number) => void,
  signal?: AbortSignal,
): Promise<void> {
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.open("PUT", url);
    xhr.setRequestHeader("Content-Type", type);
    xhr.upload.onprogress = (event) => {
      if (event.lengthComputable && event.total > 0) progress(event.loaded / event.total);
    };
    xhr.onload = () =>
      xhr.status >= 200 && xhr.status < 300 ? resolve() : reject(new BuilderError("upload_failed"));
    xhr.onerror = () => reject(new BuilderError("upload_failed"));
    xhr.onabort = () => reject(new BuilderError("upload_cancelled"));
    signal?.addEventListener("abort", () => xhr.abort(), { once: true });
    xhr.send(file);
  });
}

export async function uploadSlot(): Promise<{ id: string; url: string }> {
  const row = record(await call("/api/v1/builder/upload-url", "POST"));
  const url = text(row["upload_url"], 8192);
  if (!url.startsWith("https://")) throw new Error("invalid_response");
  return { id: text(row["upload_id"], 128), url };
}

export function emptyDraft(): Draft {
  return { title: "", loudnorm: false, items: [] };
}

export function moveItem(items: Item[], index: number, by: -1 | 1): Item[] {
  const target = index + by,
    a = items[index],
    b = items[target];
  if (!a || !b) return items;
  const next = [...items];
  next[index] = b;
  next[target] = a;
  return next;
}

export function duration(seconds: number): string {
  return durationText(seconds, "media");
}
