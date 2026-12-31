// Local backup, version 1. A four-byte big-endian metadata length precedes
// UTF-8 metadata and the indexed originals. No object URLs or external reads.
import { record } from "../api";
import { decodeDraft, integer, list, text } from "../builder";
import { decodeKeptCover, keptCoverImage } from "../cover-store";
import { decodeDrawing } from "../pixel-drawings";
import { decodeItem } from "../studio-media";
import type { HostedStudioState, StudioIndex } from "./state";
import { sha256Hex } from "./storage";

const maxHeader = 64 * 1024 * 1024;
const numeric = (n: unknown, min = 0) => integer(n, min, Number.MAX_SAFE_INTEGER);
const invalid = () => new Error("invalid_archive");

function decodeIndex(value: unknown): StudioIndex {
  const row = record(value);
  if (row["schemaVersion"] !== 1 || typeof row["mediaEnabled"] !== "boolean") throw invalid();
  const index: StudioIndex = {
    schemaVersion: 1,
    nextId: numeric(row["nextId"], 1),
    drafts: list(row["drafts"], 10000, (input) => {
      const d = record(input);
      return {
        id: numeric(d["id"], 1),
        revision: numeric(d["revision"], 1),
        updated_at: numeric(d["updated_at"]),
        draft: decodeDraft(d["draft"]),
      };
    }),
    drawings: list(row["drawings"], 10000, decodeDrawing),
    covers: list(row["covers"], 10000, (input) => {
      const c = record(input),
        id = numeric(c["id"], 1),
        cover = "kept:" + id;
      const { design } = decodeKeptCover({
        cover,
        image: keptCoverImage(cover),
        design: c["design"],
      });
      return { id, design, created_at: numeric(c["created_at"]) };
    }),
    media: list(row["media"], 5000, decodeItem),
    mediaEnabled: row["mediaEnabled"],
    mediaLimitBytes: numeric(row["mediaLimitBytes"]),
  };
  const ids = [...index.drafts, ...index.drawings, ...index.media, ...index.covers].map(
    (item) => item.id,
  );
  if (ids.some((id) => id >= index.nextId) || new Set(ids).size !== ids.length) throw invalid();
  return index;
}

function required(index: StudioIndex) {
  const keys = new Map<string, number>();
  for (const item of index.media) keys.set("media:" + item.id, item.bytes);
  for (const c of index.covers) {
    keys.set("cover:" + c.id, 0);
    for (const p of c.design.pictures) keys.set("coverpic:" + p.picture, 0);
  }
  return keys;
}

export async function exportStudio(state: HostedStudioState): Promise<Blob> {
  const index = await state.load();
  const files = [];
  const parts: Blob[] = [];
  const needed = required(index);
  for (const key of await state.store.keys()) {
    const blob = await state.store.getBlob(key);
    if (!blob) throw invalid();
    const size = blob.bytes.length;
    if (needed.get(key) && needed.get(key) !== size) throw invalid();
    needed.delete(key);
    files.push({ key, size, type: blob.contentType, digest: await sha256Hex(blob.bytes) });
    parts.push(new Blob([blob.bytes as BlobPart]));
  }
  if (needed.size) throw invalid();
  const header = new TextEncoder().encode(JSON.stringify({ version: 1, index, files }));
  if (header.length > maxHeader) throw invalid();
  const prefix = new DataView(new ArrayBuffer(4));
  prefix.setUint32(0, header.length);
  return new Blob([prefix, header, ...parts], { type: "application/octet-stream" });
}

function decodeFile(input: unknown) {
  const row = record(input),
    key = text(row["key"], 80),
    type = text(row["type"], 80);
  if (!/^(?:(?:media|cover):[1-9]\d*|coverpic:[0-9a-f]{64})$/.test(key)) throw invalid();
  return { key, type, size: numeric(row["size"], 1), digest: text(row["digest"], 64) };
}

export async function importStudio(state: HostedStudioState, file: File) {
  await checkEmpty(state);
  const length = new DataView(await file.slice(0, 4).arrayBuffer()).getUint32(0);
  if (length > maxHeader || length + 4 > file.size) throw invalid();
  const header = record(JSON.parse(await file.slice(4, 4 + length).text()));
  if (header["version"] !== 1) throw invalid();
  const index = decodeIndex(header["index"]);
  await importBlobs(state, file, header, index, length);
  await state.store.putJSON("studio_index", index, true);
}
async function importBlobs(
  state: HostedStudioState,
  file: File,
  header: Record<string, unknown>,
  index: StudioIndex,
  length: number,
) {
  const needed = required(index);
  let pos = 4 + length;
  const seen = new Set<string>();
  for (const { key, type, size, digest } of list(header["files"], 20000, decodeFile)) {
    if (pos + size > file.size || seen.has(key)) throw invalid();
    if (!needed.has(key) && key !== "coverpic:" + digest) throw invalid();
    if (needed.get(key) && needed.get(key) !== size) throw invalid();
    if (key.startsWith("coverpic:") && key !== "coverpic:" + digest) throw invalid();
    const bytes = new Uint8Array(await file.slice(pos, pos + size).arrayBuffer());
    if ((await sha256Hex(bytes)) !== digest) throw invalid();
    state.store.putBlob(key, bytes, type);
    pos += size;
    seen.add(key);
    needed.delete(key);
  }
  if (pos !== file.size || needed.size) throw invalid();
}

async function checkEmpty(state: HostedStudioState) {
  const current = await state.load();
  if (
    current.drafts.length ||
    current.drawings.length ||
    current.covers.length ||
    current.media.length ||
    (await state.store.keys()).length
  )
    throw new Error("not_empty");
}
