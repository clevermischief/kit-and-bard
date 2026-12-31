// Studio files: the parent's working files kept on this server so they can be used
// again later: audio added to drafts, pictures pulled into Pixel Lab and the pictures behind
// own covers. On with no limit by default; the parent can turn it off or set a limit in
// Settings, and a hosted Studio keeps nothing here.
import { record } from "./api";
import type { StudioMediaItem, StudioMediaList } from "./api/types.gen";
import { audioType, BuilderError, call } from "./builder";
import { m } from "./paraglide/messages.js";

export const MEDIA_KINDS = ["audio", "picture", "cover"] as const;
export type MediaKind = (typeof MEDIA_KINDS)[number];
const MAX_ID = Number.MAX_SAFE_INTEGER;

function str(value: unknown, max: number): string {
  if (typeof value !== "string" || value.length > max) throw new Error("invalid_response");
  return value;
}

function num(value: unknown): number {
  if (typeof value !== "number" || !Number.isSafeInteger(value) || value < 0 || value > MAX_ID)
    throw new Error("invalid_response");
  return value;
}

export function decodeItem(value: unknown): StudioMediaItem {
  const row = record(value),
    id = num(row["id"]),
    kind = str(row["kind"], 10),
    url = str(row["url"], 80);
  if (!MEDIA_KINDS.includes(kind as MediaKind) || url !== `/api/v1/studio/media/${id}/file`)
    throw new Error("invalid_response");
  return {
    id,
    kind,
    url,
    name: str(row["name"], 1000),
    content_type: str(row["content_type"], 80),
    bytes: num(row["bytes"]),
    created_at: num(row["created_at"]),
    used_at: num(row["used_at"]),
  };
}

export function decodeMediaList(value: unknown): StudioMediaList {
  const row = record(value),
    items = row["items"];
  if (!Array.isArray(items) || items.length > 5000) throw new Error("invalid_response");
  return {
    available: row["available"] === true,
    enabled: row["enabled"] === true,
    limit_bytes: num(row["limit_bytes"]),
    used_bytes: num(row["used_bytes"]),
    items: items.map(decodeItem),
  };
}

export async function getMedia(): Promise<StudioMediaList> {
  return decodeMediaList(await call("/api/v1/studio/media", "GET"));
}

export async function saveMediaSettings(
  enabled: boolean,
  limitBytes: number,
): Promise<StudioMediaList> {
  return decodeMediaList(
    await call("/api/v1/studio/media/settings", "PUT", { enabled, limit_bytes: limitBytes }),
  );
}

export async function deleteMedia(id: number): Promise<void> {
  await call(`/api/v1/studio/media/${id}`, "DELETE");
}

/** The type a file is kept under. An audio file whose ending Studio knows goes by that
 *  ending: browsers type a book file (.m4b) in ways that are refused here and that a
 *  browser will not play back. */
export function keptType(kind: MediaKind, name: string, type: string): string {
  const known = kind === "audio" ? audioType({ name, type: "" }) : "";
  return known || type || "application/octet-stream";
}

// saveMedia sends one file as it is. Its type travels as the request's own, never a form's.
export async function saveMedia(
  file: Blob,
  kind: MediaKind,
  name: string,
): Promise<StudioMediaItem> {
  const type = keptType(kind, name, file.type);
  const response = await fetch(
    `/api/v1/studio/media?kind=${kind}&name=${encodeURIComponent(name)}`,
    {
      method: "POST",
      credentials: "same-origin",
      cache: "no-store",
      headers: { "Content-Type": type },
      body: file,
    },
  );
  if (!response.ok) {
    let code = "request_failed";
    try {
      const row = record(await response.json());
      if (typeof row["error"] === "string") code = row["error"];
    } catch {
      /* keep it */
    }
    throw new BuilderError(code);
  }
  return decodeItem(await response.json());
}

// keeping asks the server once per page whether files are kept at all.
let keeping: Promise<boolean> | undefined;

// keepFile keeps a working file when Studio files are on, and never stands in the way of
// the work itself: a full store or a failure is left for Settings to show. It answers
// whether the file was kept.
export async function keepFile(file: Blob, kind: MediaKind, name: string): Promise<boolean> {
  keeping ??= getMedia().then(
    (list) => list.available && list.enabled,
    () => false,
  );
  if (!(await keeping)) return false;
  try {
    await saveMedia(file, kind, name);
    return true;
  } catch (e) {
    if (e instanceof BuilderError && e.code === "media_off") keeping = Promise.resolve(false);
    return false;
  }
}

// forgetKeeping makes the next keepFile ask again, after Settings changed.
export function forgetKeeping(): void {
  keeping = undefined;
}

// openMedia reads a kept file back as a File, to use it again.
export async function openMedia(item: StudioMediaItem): Promise<File> {
  const response = await fetch(item.url, { credentials: "same-origin" });
  if (!response.ok) throw new BuilderError("media_not_found");
  return new File([await response.blob()], item.name, { type: item.content_type });
}

// mediaSize is bytes as a parent reads them: 12 MB, 1.4 GB.
export function mediaSize(bytes: number): string {
  if (bytes >= 1 << 30) return m.media_size_gb({ n: (bytes / (1 << 30)).toFixed(1) });
  if (bytes >= 1 << 20) return m.media_size_mb({ n: String(Math.round(bytes / (1 << 20))) });
  return m.media_size_kb({ n: String(Math.max(1, Math.round(bytes / 1024))) });
}

// openMediaFile reads a kept file back by its ID alone, as Pixel Lab is opened with it.
export async function openMediaFile(id: number): Promise<File> {
  const response = await fetch(`/api/v1/studio/media/${id}/file`, { credentials: "same-origin" });
  if (!response.ok) throw new BuilderError("media_not_found");
  const blob = await response.blob();
  return new File([blob], "picture", { type: blob.type });
}
