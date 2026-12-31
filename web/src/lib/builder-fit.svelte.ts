// The files of one open draft that must be made to fit a card. A file too big or too
// long for one track is kept in Studio files, and then the parent looks over how the server
// would cut it before anything is made. One file is looked over at a time.
import { SvelteMap } from "svelte/reactivity";
import type { BuilderLimits, StudioMediaItem } from "./api/types.gen";
import { audioType, BuilderError } from "./builder";
import type { Row } from "./builder-tracks";
import { needsFit } from "./fit";
import { keepAudio, localSeconds } from "./kept-audio";
import { isZip } from "./picked";

// rowSeconds is how long a chapter plays for, as far as is known: audio Yoto has, or a
// piece on its way. A stream has no length.
function rowSeconds(row: Row): number {
  const own = (r: { item: Row["item"] }) => r.item.audio?.duration ?? r.item.copy?.seconds ?? 0;
  return row.tracks.length > 0 ? row.tracks.reduce((sum, track) => sum + own(track), 0) : own(row);
}

/** How long a draft's chapters play for, leaving out the one with key except. */
export function draftSeconds(rows: Row[], except = 0): number {
  return rows.reduce((sum, row) => sum + (row.key === except ? 0 : rowSeconds(row)), 0);
}

// FitJob is one file on its way to being cut: being kept, kept and waiting to be looked
// over, or failed with the server's code.
export interface FitJob {
  key: number;
  name: string;
  state: "keeping" | "kept" | "failed";
  progress: number; // 0 to 1 while it is being kept
  error: string;
  media: StudioMediaItem | null;
  replaces: number; // the key of the chapter the new ones take the place of, or 0
}

export class FitQueue {
  jobs = $state<FitJob[]>([]);
  #next = 1;
  #files = new SvelteMap<number, File>();
  #stops = new SvelteMap<number, AbortController>();

  /** Splits picked files into those that go as they are and those too big or too long for
   *  one track. A zip, a file that is not audio, and a file whose length the browser cannot
   *  read go as they are, to be opened or refused as before. */
  async sort(files: File[], limits: BuilderLimits): Promise<{ plain: File[]; big: File[] }> {
    const big = await Promise.all(
      files.map(async (file) => {
        if (isZip(file) || !audioType(file)) return false;
        if (file.size > limits.upload_bytes) return true;
        return needsFit(file.size, await localSeconds(file), limits);
      }),
    );
    return { plain: files.filter((_, i) => !big[i]), big: files.filter((_, i) => big[i]) };
  }

  /** Keeps each file in Studio files; each is looked over once it is there. */
  take(files: File[], replaces = 0): void {
    for (const file of files) {
      const key = this.#next++;
      this.#files.set(key, file);
      this.jobs.push({
        key,
        name: file.name,
        state: "keeping",
        progress: 0,
        error: "",
        media: null,
        replaces,
      });
      void this.#keep(key);
    }
  }

  /** Looks over a file that is already in Studio files. */
  takeKept(media: StudioMediaItem): void {
    this.jobs.push({
      key: this.#next++,
      name: media.name,
      state: "kept",
      progress: 1,
      error: "",
      media,
      replaces: 0,
    });
  }

  #job(key: number): FitJob | undefined {
    return this.jobs.find((job) => job.key === key);
  }

  async #keep(key: number): Promise<void> {
    const file = this.#files.get(key),
      stop = new AbortController();
    if (!file) return;
    this.#stops.set(key, stop);
    try {
      const media = await keepAudio(
        file,
        (fraction) => {
          const job = this.#job(key);
          if (job) job.progress = fraction;
        },
        stop.signal,
      );
      const job = this.#job(key);
      if (job) Object.assign(job, { state: "kept", progress: 1, media });
      this.#files.delete(key);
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

  /** Keeps a failed file again. */
  retry(key: number): void {
    const job = this.#job(key);
    if (!job || job.state !== "failed" || !this.#files.has(key)) return;
    Object.assign(job, { state: "keeping", progress: 0, error: "" });
    void this.#keep(key);
  }

  /** Whether a failed file is still here to be kept again. */
  canRetry(key: number): boolean {
    return this.#files.has(key);
  }

  /** Lets a file go: one being kept is stopped, and one kept stays in Studio files. */
  drop(key: number): void {
    this.#stops.get(key)?.abort();
    this.#files.delete(key);
    this.jobs = this.jobs.filter((job) => job.key !== key);
  }

  /** The file to look over now: the first one kept. */
  get current(): FitJob | undefined {
    return this.jobs.find((job) => job.state === "kept");
  }

  close(): void {
    for (const stop of this.#stops.values()) stop.abort();
  }
}
