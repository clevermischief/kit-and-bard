// The files of one open draft that this server is fetching from web addresses. Each
// says how far it has got; one that arrives is handed on to be added as a chapter, and one
// that fails says why and can be tried again.
import { SvelteMap } from "svelte/reactivity";
import type { StudioMediaItem } from "./api/types.gen";
import { BuilderError } from "./builder";
import { fetchOnServer } from "./web-fetch";

export interface FetchJob {
  key: number;
  address: string;
  name: string; // the file's name once the site has answered, "" before
  state: "waiting" | "fetching" | "failed";
  received: number;
  total: number; // as the site states it; -1 or 0 when it is not known
  error: string;
}

export class FetchQueue {
  jobs = $state<FetchJob[]>([]);
  #next = 1;
  #stops = new SvelteMap<number, AbortController>();
  #arrived: (item: StudioMediaItem) => void;

  /** arrived is told each file once it is in Your files. */
  constructor(arrived: (item: StudioMediaItem) => void) {
    this.#arrived = arrived;
  }

  /** Has the server fetch the file at an address. */
  take(address: string): void {
    const key = this.#next++;
    this.jobs.push({
      key,
      address: address.trim(),
      name: "",
      state: "waiting",
      received: 0,
      total: 0,
      error: "",
    });
    void this.#run(key);
  }

  #job(key: number): FetchJob | undefined {
    return this.jobs.find((job) => job.key === key);
  }

  async #run(key: number): Promise<void> {
    const first = this.#job(key),
      stop = new AbortController();
    if (!first) return;
    this.#stops.set(key, stop);
    try {
      const item = await fetchOnServer(
        first.address,
        (seen) => {
          const job = this.#job(key);
          if (job && seen.state !== "ready" && seen.state !== "failed")
            Object.assign(job, {
              name: seen.name,
              state: seen.state,
              received: seen.received,
              total: seen.total,
            });
        },
        stop.signal,
      );
      this.jobs = this.jobs.filter((job) => job.key !== key);
      this.#arrived(item);
    } catch (e) {
      const job = this.#job(key);
      if (job)
        Object.assign(job, {
          state: "failed",
          error: e instanceof BuilderError ? e.code : "request_failed",
        });
    } finally {
      this.#stops.delete(key);
    }
  }

  /** Asks for a failed file again. */
  retry(key: number): void {
    const job = this.#job(key);
    if (!job || job.state !== "failed") return;
    Object.assign(job, { state: "waiting", name: "", received: 0, total: 0, error: "" });
    void this.#run(key);
  }

  /** Lets a file go. One still arriving is stopped on the server, and nothing of it is kept. */
  drop(key: number): void {
    this.#stops.get(key)?.abort("stop");
    this.jobs = this.jobs.filter((job) => job.key !== key);
  }

  /** The draft is closed: the fetches are no longer followed. The server carries on, and
   *  each file is in Your files when it has arrived. */
  close(): void {
    for (const stop of this.#stops.values()) stop.abort("leave");
  }
}
