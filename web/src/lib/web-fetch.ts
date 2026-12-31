// A file this server fetches from a web address into Your files, for a site that
// does not let the browser read it. The browser's own download is tried first; the
// server asks only for the one address the parent gave.
import { record } from "./api";
import type { BuilderFetch, StudioMediaItem } from "./api/types.gen";
import { BuilderError, call, integer, text } from "./builder";
import { getMedia } from "./studio-media";

export const FETCH_STATES = ["waiting", "fetching", "ready", "failed"] as const;
const POLL = 1000; // ms between looks at a fetch
const MAX = Number.MAX_SAFE_INTEGER;

export function decodeFetch(value: unknown): BuilderFetch {
  const row = record(value),
    id = text(row["id"], 64);
  if (!/^[a-z0-9]+$/.test(id)) throw new Error("invalid_response");
  return {
    id,
    state: text(row["state"], 10, FETCH_STATES),
    name: text(row["name"], 1000),
    received: integer(row["received"], 0, MAX),
    total: integer(row["total"], -1, MAX),
    media: integer(row["media"], 0, MAX),
    error: text(row["error"], 40),
  };
}

/** Whether to ask the server for a file the browser could not get. It is asked when the
 *  site refused the browser, and for a plain http address, which a browser on an https
 *  page cannot ask at all and the server takes only on the home network. */
export function serverCanTry(code: string, address: string, offered: boolean): boolean {
  if (!offered) return false;
  if (code === "address_blocked" || code === "address_refused") return true;
  return code === "address_invalid" && /^http:\/\/[^/]/i.test(address.trim());
}

/** What a fetch is called while it runs: the file's name once its site has answered, and
 *  the site's own name before that. The rest of an address may carry a key, and is not shown. */
export function fetchName(name: string, address: string): string {
  if (name) return name;
  try {
    return new URL(address).hostname || address;
  } catch {
    return address;
  }
}

/** Whether a file that was not fetched can go on as a stream instead: a live stream, or a
 *  site that will not hand the file over. */
export function fetchStreamable(code: string): boolean {
  return code === "fetch_stream" || code === "fetch_refused";
}

const AGAIN = [
  "fetch_stalled",
  "fetch_failed",
  "fetch_busy",
  "fetch_unknown",
  "fetch_keep",
  "fetch_cancelled",
  "media_full",
  "request_failed",
];

/** Whether asking again can help: only where the address itself was not what was wrong. */
export function fetchRetryable(code: string): boolean {
  return AGAIN.includes(code);
}

/** Waits ms, or less when the signal aborts. */
function pause(ms: number, signal?: AbortSignal): Promise<void> {
  return new Promise((resolve) => {
    const timer = setTimeout(done, ms);
    function done() {
      clearTimeout(timer);
      signal?.removeEventListener("abort", done);
      resolve();
    }
    signal?.addEventListener("abort", done, { once: true });
  });
}

/** Has the server fetch the file and keep it in Your files. look is told how the fetch
 *  stands at each look. Aborting with the reason "stop" stops the server's fetch too; any
 *  other abort only stops following it, and the file still arrives in Your files. The
 *  failure's code is thrown. */
export async function fetchOnServer(
  address: string,
  look: (job: BuilderFetch) => void,
  signal?: AbortSignal,
  wait = POLL,
): Promise<StudioMediaItem> {
  const left = async (id: string): Promise<never> => {
    if (signal?.reason === "stop")
      await call(`/api/v1/builder/fetches/${id}/cancel`, "POST").catch(() => undefined);
    throw new BuilderError("fetch_cancelled");
  };
  let job = decodeFetch(await call("/api/v1/builder/fetches", "POST", { address }));
  for (;;) {
    look(job);
    if (signal?.aborted) return left(job.id);
    if (job.state === "ready") break;
    if (job.state === "failed") throw new BuilderError(job.error || "fetch_failed");
    await pause(wait, signal);
    if (signal?.aborted) return left(job.id);
    job = decodeFetch(await call(`/api/v1/builder/fetches/${job.id}`, "GET"));
  }
  const kept = (await getMedia()).items.find(
    (item) => item.id === job.media && item.kind === "audio",
  );
  if (!kept) throw new BuilderError("fetch_keep");
  return kept;
}
