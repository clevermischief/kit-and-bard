// Files a parent picks, drops or pastes into the builder, including the audio inside a zip.
// A zip is read where it is: only its list of files is loaded up front, and each
// entry is unpacked by the browser's own decompressor when its turn to upload comes. Nothing
// is stored.
import { audioType, byName } from "./builder";

export interface Picked {
  name: string; // the file's own name, without any folder inside a zip
  size: number; // bytes once unpacked
  type: string; // audio type, "" when not audio
  open(): Promise<Blob>;
}

export function fromFile(file: File): Picked {
  return {
    name: file.name,
    size: file.size,
    type: audioType(file),
    open: () => Promise.resolve(file),
  };
}

const ZIP_TYPES = ["application/zip", "application/x-zip-compressed", "application/x-zip"];
export const isZip = (file: { name: string; type: string }): boolean =>
  ZIP_TYPES.includes(file.type) || /\.zip$/i.test(file.name);

const MAX_DIRECTORY = 16 << 20; // a zip's list of files; real albums and books need far less
const MAX_ENTRIES = 5000;

// readZip lists the audio files in a zip. Folders, hidden files, macOS resource forks,
// encrypted entries and compression other than stored or deflate are skipped.
export async function readZip(file: Blob): Promise<Picked[]> {
  const { entries, size, offset } = await endRecord(file);
  if (size > MAX_DIRECTORY || entries > MAX_ENTRIES || offset + size > file.size)
    throw new Error("not_a_zip");
  const dir = new DataView(await file.slice(offset, offset + size).arrayBuffer());
  const found: Picked[] = [];
  for (const e of directory(dir, entries)) {
    const name = e.path.split("/").pop() ?? "";
    const type = usable(e, name) ? audioType({ name, type: "" }) : "";
    if (type !== "")
      found.push({
        name,
        size: e.size,
        type,
        open: () => unpack(file, e.local, e.packed, e.method, type),
      });
  }
  return found.sort(byName);
}

const usable = (e: ZipEntry, name: string): boolean =>
  name !== "" &&
  !name.startsWith(".") &&
  !e.path.startsWith("__MACOSX/") &&
  !e.encrypted &&
  (e.method === 0 || e.method === 8);

// endRecord finds where the central directory is, from the end record at the zip's tail.
async function endRecord(file: Blob): Promise<{ entries: number; size: number; offset: number }> {
  const tailSize = Math.min(file.size, 22 + 0xffff);
  const tail = new DataView(await file.slice(file.size - tailSize).arrayBuffer());
  let eocd = -1;
  for (let i = tail.byteLength - 22; i >= 0; i--)
    if (tail.getUint32(i, true) === 0x06054b50) {
      eocd = i;
      break;
    }
  if (eocd < 0) throw new Error("not_a_zip");
  const entries = tail.getUint16(eocd + 10, true),
    size = tail.getUint32(eocd + 12, true),
    offset = tail.getUint32(eocd + 16, true);
  if (entries === 0xffff || size === 0xffffffff || offset === 0xffffffff)
    return zip64(file, file.size - tailSize + eocd);
  return { entries, size, offset };
}

interface ZipEntry {
  path: string;
  method: number;
  encrypted: boolean;
  packed: number;
  size: number;
  local: number;
}

// directory reads a zip's central directory: one record per file, folder or link.
function directory(dir: DataView, entries: number): ZipEntry[] {
  const names = new TextDecoder();
  const all: ZipEntry[] = [];
  for (let at = 0, n = 0; n < entries; n++) {
    if (at + 46 > dir.byteLength || dir.getUint32(at, true) !== 0x02014b50)
      throw new Error("not_a_zip");
    const nameLength = dir.getUint16(at + 28, true),
      extraLength = dir.getUint16(at + 30, true),
      commentLength = dir.getUint16(at + 32, true);
    const entry: ZipEntry = {
      path: names.decode(new Uint8Array(dir.buffer, dir.byteOffset + at + 46, nameLength)),
      method: dir.getUint16(at + 10, true),
      encrypted: (dir.getUint16(at + 8, true) & 1) === 1,
      packed: dir.getUint32(at + 20, true),
      size: dir.getUint32(at + 24, true),
      local: dir.getUint32(at + 42, true),
    };
    readZip64Extra(dir, at + 46 + nameLength, extraLength, entry);
    all.push(entry);
    at += 46 + nameLength + extraLength + commentLength;
  }
  return all;
}

async function zip64(
  file: Blob,
  eocdAt: number,
): Promise<{ entries: number; size: number; offset: number }> {
  const locator = new DataView(await file.slice(eocdAt - 20, eocdAt).arrayBuffer());
  if (locator.byteLength < 20 || locator.getUint32(0, true) !== 0x07064b50)
    throw new Error("not_a_zip");
  const at = Number(locator.getBigUint64(8, true));
  const record = new DataView(await file.slice(at, at + 56).arrayBuffer());
  if (record.byteLength < 56 || record.getUint32(0, true) !== 0x06064b50)
    throw new Error("not_a_zip");
  return {
    entries: Number(record.getBigUint64(32, true)),
    size: Number(record.getBigUint64(40, true)),
    offset: Number(record.getBigUint64(48, true)),
  };
}

// readZip64Extra replaces the 32-bit fields marked 0xffffffff with their 64-bit values.
function readZip64Extra(
  dir: DataView,
  at: number,
  length: number,
  sizes: { packed: number; size: number; local: number },
): void {
  for (let end = at + length; at + 4 <= end;) {
    const id = dir.getUint16(at, true),
      fieldLength = dir.getUint16(at + 2, true);
    if (id === 0x0001) {
      let p = at + 4;
      const next = (): number => {
        const v = Number(dir.getBigUint64(p, true));
        p += 8;
        return v;
      };
      if (sizes.size === 0xffffffff) sizes.size = next();
      if (sizes.packed === 0xffffffff) sizes.packed = next();
      if (sizes.local === 0xffffffff) sizes.local = next();
      return;
    }
    at += 4 + fieldLength;
  }
}

async function unpack(
  file: Blob,
  local: number,
  packed: number,
  method: number,
  type: string,
): Promise<Blob> {
  const header = new DataView(await file.slice(local, local + 30).arrayBuffer());
  if (header.byteLength < 30 || header.getUint32(0, true) !== 0x04034b50)
    throw new Error("not_a_zip");
  const start = local + 30 + header.getUint16(26, true) + header.getUint16(28, true);
  const data = file.slice(start, start + packed, type);
  if (method === 0) return data;
  const unpacked = await new Response(
    data.stream().pipeThrough(new DecompressionStream("deflate-raw")),
  ).blob();
  return new Blob([unpacked], { type });
}

// expand turns picked files into uploads: each zip becomes the audio inside it. Files that
// are neither come back as refused names, with any zip that could not be read.
export async function expand(files: File[]): Promise<{ picked: Picked[]; refused: string[] }> {
  const picked: Picked[] = [],
    refused: string[] = [];
  for (const file of [...files].sort(byName)) {
    if (!isZip(file)) {
      picked.push(fromFile(file));
      continue;
    }
    try {
      const inside = await readZip(file);
      if (inside.length === 0) refused.push(file.name);
      picked.push(...inside);
    } catch {
      refused.push(file.name);
    }
  }
  return { picked, refused };
}

// AddressError says why a web address could not be added, as a code the page translates.
export class AddressError extends Error {}

// fromAddress downloads one file the parent named: an audio file or a zip of them. The
// browser asks without cookies or a referrer and keeps the file in memory only. A site
// that does not allow the browser to read it fails as "address_blocked"; the page then offers
// to add the address as a stream.
export async function fromAddress(
  address: string,
  maxBytes: number,
  progress?: (fraction: number) => void,
): Promise<Picked[]> {
  const { url, response, body } = await download(address);
  const declared = Number(response.headers.get("Content-Length") ?? "0");
  if (declared > maxBytes) {
    void body.cancel();
    throw new AddressError("address_too_big");
  }
  const name = addressName(url);
  const kind =
    (response.headers.get("Content-Type") ?? "").split(";")[0]?.trim().toLowerCase() ?? "";
  const zip = isZip({ name, type: kind });
  const type = zip ? "" : audioType({ name, type: kind });
  if (!zip && type === "") {
    void body.cancel();
    throw new AddressError("address_not_audio");
  }
  const blob = await readLimited(body, maxBytes, declared, progress);
  if (!zip) {
    const file = new Blob([blob], { type });
    return [{ name, size: file.size, type, open: () => Promise.resolve(file) }];
  }
  const inside = await readZip(blob).catch(() => [] as Picked[]);
  if (inside.length === 0) throw new AddressError("address_not_audio");
  return inside;
}

// download asks for an https address without cookies or a referrer.
async function download(
  address: string,
): Promise<{ url: URL; response: Response; body: ReadableStream<Uint8Array> }> {
  let url: URL;
  try {
    url = new URL(address.trim());
  } catch {
    throw new AddressError("address_invalid");
  }
  if (url.protocol !== "https:" || url.username || url.password)
    throw new AddressError("address_invalid");
  let response: Response;
  try {
    response = await fetch(url, {
      credentials: "omit",
      referrerPolicy: "no-referrer",
      cache: "no-store",
      redirect: "follow",
    });
  } catch {
    throw new AddressError("address_blocked");
  }
  if (!response.ok || !response.body) throw new AddressError("address_refused");
  return { url, response, body: response.body };
}

// addressName is the file name at the end of the address, or "audio" when it has none.
function addressName(url: URL): string {
  const last = url.pathname.split("/").filter(Boolean).pop() ?? "";
  try {
    return decodeURIComponent(last) || "audio";
  } catch {
    return last || "audio";
  }
}

async function readLimited(
  body: ReadableStream<Uint8Array>,
  maxBytes: number,
  declared: number,
  progress?: (fraction: number) => void,
): Promise<Blob> {
  const reader = body.getReader(),
    parts: Uint8Array[] = [];
  let read = 0;
  for (;;) {
    const { done, value } = await reader.read();
    if (done) break;
    read += value.byteLength;
    if (read > maxBytes) {
      void reader.cancel();
      throw new AddressError("address_too_big");
    }
    parts.push(value);
    if (declared > 0) progress?.(Math.min(read / declared, 1));
  }
  return new Blob(parts as BlobPart[]);
}
