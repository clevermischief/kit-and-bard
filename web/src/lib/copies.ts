// Copying a connected title's audio onto a card. The server fetches the originals
// from the service, makes each piece and uploads it to Yoto itself, so the page may close; the page only asks how
// a job stands and puts each reference into the draft as it arrives. No address of the
// service or of Yoto's upload ever reaches the browser.
import { record } from "./api";
import type {
  BuilderCopyJob,
  BuilderCopyPiece,
  BuilderCopyPlan,
  BuilderCopyPlanPiece,
  BuilderCopyProgress,
  BuilderCopyRequest,
} from "./api/types.gen";
import { BuilderError, call, decodeAudio } from "./builder";

export const COPY_LAYOUTS = ["whole", "parts", "chunks"] as const;
export type CopyLayout = (typeof COPY_LAYOUTS)[number];
export const PIECE_STATES = [
  "waiting",
  "preparing",
  "copying",
  "transcoding",
  "ready",
  "failed",
] as const;
// CHUNK_MINUTES are the chunk lengths offered; the middle one is chosen to begin with.
export const CHUNK_MINUTES = [10, 20, 30] as const;

const ID = /^[A-Za-z0-9._~-]{1,128}$/;
const MAX = Number.MAX_SAFE_INTEGER;

function id(value: unknown): string {
  if (typeof value !== "string" || !ID.test(value)) throw new Error("invalid_response");
  return value;
}

function count(value: unknown, max = MAX): number {
  if (typeof value !== "number" || !Number.isSafeInteger(value) || value < 0 || value > max)
    throw new Error("invalid_response");
  return value;
}

function seconds(value: unknown): number {
  if (typeof value !== "number" || !Number.isFinite(value) || value < 0 || value > 1e9)
    throw new Error("invalid_response");
  return value;
}

function text(value: unknown, max: number, allowed?: readonly string[]): string {
  if (typeof value !== "string" || value.length > max || (allowed && !allowed.includes(value)))
    throw new Error("invalid_response");
  return value;
}

function list<T>(value: unknown, max: number, each: (v: unknown) => T): T[] {
  if (!Array.isArray(value) || value.length > max) throw new Error("invalid_response");
  return value.map(each);
}

function decodePlanPiece(value: unknown): BuilderCopyPlanPiece {
  const row = record(value);
  return {
    id: id(row["id"]),
    number: count(row["number"], 2000),
    title: text(row["title"], 500),
    parts: list(row["parts"], 2000, (v) => count(v, 100000)),
    of_part: list(row["of_part"], 2, (v) => count(v, 2000)),
    start: seconds(row["start"]),
    seconds: seconds(row["seconds"]),
    bytes: count(row["bytes"]),
  };
}

export function decodeCopyPlan(value: unknown): BuilderCopyPlan {
  const row = record(value);
  return {
    layout: text(row["layout"], 10, COPY_LAYOUTS),
    pieces: list(row["pieces"], 2000, decodePlanPiece),
  };
}

function decodeCopyPiece(value: unknown): BuilderCopyPiece {
  const row = record(value);
  return {
    id: id(row["id"]),
    number: count(row["number"], 2000),
    title: text(row["title"], 2000),
    state: text(row["state"], 20, PIECE_STATES),
    audio: row["audio"] === null || row["audio"] === undefined ? null : decodeAudio(row["audio"]),
    error: text(row["error"], 80),
    from: seconds(row["from"] ?? 0),
    to: seconds(row["to"] ?? 0),
  };
}

export function decodeCopyJob(value: unknown): BuilderCopyJob {
  const row = record(value);
  return {
    id: text(row["id"], 64),
    service: count(row["service"]),
    item: row["item"] === "" ? "" : id(row["item"]), // a kept file's job names no title
    media: count(row["media"] ?? 0),
    pieces: list(row["pieces"], 2000, decodeCopyPiece),
  };
}

// getCopyPlan lays a title's originals out as pieces for a layout; the server plans and cuts
// them itself.
export async function getCopyPlan(
  service: number,
  item: string,
  layout: CopyLayout,
  target: number,
): Promise<BuilderCopyPlan> {
  const query = new URLSearchParams({ service: String(service), item, layout });
  if (layout === "chunks") query.set("target", String(target));
  return decodeCopyPlan(await call(`/api/v1/builder/copies/plan?${query.toString()}`, "GET"));
}

// PREPARING is the answer while the service is still getting the title's files, as when it
// downloads a bought book first. Asking again is what keeps it at work.
const PREPARING = "service_files_preparing";
const PREPARING_DELAY = 3000;

// decodeProgress reads how far the service is, or null when it does not say. A progress this
// page cannot read is not a reason to stop waiting.
export function decodeProgress(value: unknown): BuilderCopyProgress | null {
  try {
    const row = record(value);
    return {
      state: text(row["state"], 20, ["waiting", "downloading"]),
      ahead: count(row["ahead"]),
      received: count(row["received"]),
      total: count(row["total"]),
    };
  } catch {
    return null;
  }
}

// whenPrepared asks until the service has the files. waiting is called each time it has not,
// with how far it is; once wanted answers no, it stops asking and answers null.
export async function whenPrepared<T>(
  ask: () => Promise<T>,
  wanted: () => boolean,
  waiting: (progress: BuilderCopyProgress | null) => void,
  delay = PREPARING_DELAY,
): Promise<T | null> {
  for (;;) {
    let progress: BuilderCopyProgress | null;
    try {
      const answer = await ask();
      return wanted() ? answer : null;
    } catch (e) {
      if (!wanted()) return null;
      if (!(e instanceof BuilderError && e.code === PREPARING)) throw e;
      progress = decodeProgress(e.progress);
    }
    waiting(progress);
    await new Promise((resolve) => setTimeout(resolve, delay));
    if (!wanted()) return null;
  }
}

export async function startCopy(request: BuilderCopyRequest): Promise<BuilderCopyJob> {
  return decodeCopyJob(await call("/api/v1/builder/copies", "POST", request));
}

export async function getCopy(job: string): Promise<BuilderCopyJob> {
  return decodeCopyJob(await call(`/api/v1/builder/copies/${encodeURIComponent(job)}`, "GET"));
}

export async function retryCopy(job: string, pieces: string[]): Promise<BuilderCopyJob> {
  return decodeCopyJob(
    await call(`/api/v1/builder/copies/${encodeURIComponent(job)}/retry`, "POST", { pieces }),
  );
}

export async function cancelCopy(job: string): Promise<BuilderCopyJob> {
  return decodeCopyJob(
    await call(`/api/v1/builder/copies/${encodeURIComponent(job)}/cancel`, "POST"),
  );
}
