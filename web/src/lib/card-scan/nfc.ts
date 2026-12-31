// Card links may carry access-bearing signatures. Only an ID leaves the input adapter.
export function referenceID(raw: string): string | null {
  if (raw.length > 2048 || /[\s\\#]/u.test(raw)) return null;
  return (
    /^https:\/\/(?:yoto\.io\/|share\.yoto\.co\/p\/)([a-zA-Z0-9]{1,32})(?:\?[^#]*)?$/.exec(
      raw,
    )?.[1] ?? null
  );
}

export type TagRead = { id: string } | { error: "empty" | "unsupported" | "unreadable" };
function recordsOf(event: unknown): unknown[] | null {
  if (!event || typeof event !== "object" || !("message" in event)) return null;
  const msg = event.message;
  if (!msg || typeof msg !== "object" || !("records" in msg)) return null;
  return Array.isArray(msg.records) ? msg.records : null;
}

function decodeRecord(record: object): TagRead {
  if (!("recordType" in record) || record.recordType !== "url" || !("data" in record))
    return { error: "unsupported" };
  if (!(record.data instanceof DataView) || record.data.byteLength > 2048)
    return { error: "unsupported" };
  try {
    const id = referenceID(new TextDecoder("utf-8", { fatal: true }).decode(record.data));
    return id ? { id } : { error: "unsupported" };
  } catch {
    return { error: "unreadable" };
  }
}

export function readTag(event: unknown): TagRead {
  const records = recordsOf(event);
  if (!records) return { error: "unreadable" };
  if (records.length > 16) return { error: "unsupported" };
  const meaningful = records.filter(
    (record) =>
      !(
        record &&
        typeof record === "object" &&
        "recordType" in record &&
        record.recordType === "empty"
      ),
  );
  if (!meaningful.length) return { error: "empty" };
  const record = meaningful[0];
  if (meaningful.length !== 1 || !record || typeof record !== "object")
    return { error: "unsupported" };
  return decodeRecord(record);
}

interface Reader extends EventTarget {
  scan(options: { signal: AbortSignal }): Promise<void>;
}
export function readerType() {
  const platform = globalThis as typeof globalThis & { NDEFReader?: new () => Reader };
  return platform.isSecureContext ? platform.NDEFReader : undefined;
}

export async function listenForCards(signal: AbortSignal, onread: (result: TagRead) => void) {
  const ReaderType = readerType();
  if (!ReaderType) throw new DOMException("Unavailable", "NotSupportedError");
  const reader = new ReaderType();
  reader.addEventListener(
    "reading",
    (event) => {
      if (!signal.aborted) onread(readTag(event));
    },
    { signal },
  );
  reader.addEventListener(
    "readingerror",
    () => {
      if (!signal.aborted) onread({ error: "unreadable" });
    },
    { signal },
  );
  await reader.scan({ signal });
}
