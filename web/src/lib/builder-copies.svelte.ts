// The copy jobs of one open draft. The server copies a connected title's pieces and
// uploads them to Yoto itself; the page puts each piece into the draft as a track with a
// place holder (item.copy), then asks how its job stands and fills in the reference as each
// transcode finishes. The page may close: the job carries on, and an open draft follows its
// jobs again. After a server restart a job is unknown, and its unfinished pieces offer Try
// again, which starts a new job for them; a piece copied before comes back at once.
import { SvelteSet } from "svelte/reactivity";
import type {
  BuilderCopyJob,
  BuilderCopyRequest,
  BuilderLimits,
  Copy,
  Item,
  Track,
} from "./api/types.gen";
import { fromFile } from "./fit";
import { BuilderError } from "./builder";
import {
  canAddTracks,
  chapterTrack,
  pushTrack,
  trackCount,
  type TrackHost,
} from "./builder-tracks";
import type { CopiedChapter } from "./copy-layout";
import { getCopy, retryCopy, startCopy, type CopyLayout } from "./copies";

const POLL_DELAY = 2000;

// CopyRow is what the queue needs of a draft row.
export interface CopyRow {
  key: number;
  item: Item;
  failure: string;
  copyState?: string | undefined; // waiting, copying or transcoding while the piece is on its way
}

// CopyHost is the draft the queue works for.
export interface CopyHost {
  rows(): CopyRow[];
  changed(): void;
}

// CopiedTitle is a title the parent chose to copy, laid out onto chapters. With kept, the
// pieces are made from a file in Studio files instead: it names no service or title,
// and each piece's start is in the file and its seconds are how long it plays for.
export interface CopiedTitle {
  service: number;
  item: string;
  layout: CopyLayout;
  target: number; // seconds, for chunks
  loudnorm: boolean;
  chapters: CopiedChapter[];
  kept?: KeptFile;
}

// KeptFile is the kept file a title's pieces are made from, and the speed they play at in
// hundredths of the recorded one.
export interface KeptFile {
  media: number;
  name: string;
  tempo: number;
}

// stretch is what a kept file's piece records of where it came from: the file, the stretch
// of it in seconds, and the speed when it is not as recorded.
function stretch(kept: KeptFile | undefined, piece: CopiedChapter["tracks"][number]["piece"]) {
  if (!kept) return {};
  const to = Math.round((piece.start + (piece.seconds * kept.tempo) / 100) * 1000) / 1000;
  return {
    media: kept.media,
    name: kept.name,
    from: piece.start,
    to,
    ...(kept.tempo > 100 ? { tempo: kept.tempo } : {}),
  };
}

// copiedItems are the draft's new chapters for a started job: a chapter of one piece holds
// it itself, one of several holds each as a track.
export function copiedItems(title: CopiedTitle, job: string): Item[] {
  const copy = (t: CopiedChapter["tracks"][number]) => ({
    job,
    service: title.service,
    item: title.item,
    piece: t.piece.id,
    layout: title.layout,
    seconds: t.piece.seconds,
    ...(title.layout === "chunks" ? { target: title.target } : {}),
    ...(t.piece.bytes > 0 ? { bytes: t.piece.bytes } : {}),
    ...stretch(title.kept, t.piece),
  });
  return title.chapters.map((chapter) => {
    const [only] = chapter.tracks;
    if (chapter.tracks.length === 1 && only)
      return { title: chapter.title, copy: copy(only), loudnorm: title.loudnorm };
    return {
      title: chapter.title,
      tracks: chapter.tracks.map((t): Track => ({
        title: t.title,
        copy: copy(t),
        loudnorm: title.loudnorm,
      })),
    };
  });
}

// startCopied asks the server to copy every piece of a laid-out title. It answers the new
// chapters, or throws the server's code.
export async function startCopied(title: CopiedTitle): Promise<Item[]> {
  const pieces = title.chapters.flatMap((chapter) => chapter.tracks.map((t) => t.piece.id));
  const job = await startCopy({
    service: title.service,
    item: title.item,
    media: title.kept?.media ?? 0,
    tempo: title.kept?.tempo ?? 0,
    layout: title.layout,
    target: title.layout === "chunks" ? title.target : 0,
    loudnorm: title.loudnorm,
    pieces,
  });
  return copiedItems(title, job.id);
}

// addCopied starts copying a title and adds its chapters to the draft, each piece waiting
// for its audio, with a row for each track of a chapter of several. Given a chapter's key,
// every piece becomes a track of that chapter instead, after what it holds. It answers
// whether there was room; the server's code is thrown.
export async function addCopied(
  host: TrackHost,
  title: CopiedTitle,
  key?: number,
): Promise<boolean> {
  if (key !== undefined) return addCopiedTracks(host, key, title);
  const items = await startCopied(title);
  for (const item of items) {
    const row = host.row(item);
    row.tracks = (item.tracks ?? []).map((_, i) => host.row(chapterTrack(row, i)));
    host.rows().push(row);
  }
  host.changed();
  return true;
}

// asTracks is a started job's pieces as tracks, in order: a chapter of one piece is that
// piece, a chapter of several its tracks.
export function asTracks(items: Item[]): Track[] {
  return items.flatMap((item) => {
    if (item.tracks?.length) return item.tracks;
    const track: Track = { title: item.title };
    if (item.copy) track.copy = item.copy;
    if (item.loudnorm !== undefined && item.loudnorm !== null) track.loudnorm = item.loudnorm;
    return [track];
  });
}

async function addCopiedTracks(host: TrackHost, key: number, title: CopiedTitle): Promise<boolean> {
  const find = () => host.rows().find((r) => r.key === key && canAddTracks(r));
  const pieces = title.chapters.reduce((n, chapter) => n + chapter.tracks.length, 0),
    before = find();
  if (!before || pieces === 0 || trackCount(before) + pieces > host.limits().tracks) return false;
  const tracks = asTracks(await startCopied(title));
  // The chapter may have gone, or filled up, while the job started: its pieces are copied
  // all the same and reused when the title is added again.
  const row = find();
  if (!row || trackCount(row) + tracks.length > host.limits().tracks) return false;
  for (const track of tracks) pushTrack(host, row, track);
  host.changed();
  return true;
}

// fits reports whether a title's chapters still fit in the draft beside what it holds.
export function fits(title: CopiedTitle, chapters: number, limits: BuilderLimits): boolean {
  return title.chapters.length > 0 && chapters + title.chapters.length <= limits.max_items;
}

export interface CopyProgress {
  done: number;
  total: number;
  failed: number;
}

// progress counts a draft's copied pieces: done, all of them and failed, over every job
// still under way. Nothing is under way when done + failed reaches total.
export function progress(rows: CopyRow[]): CopyProgress {
  const copied = rows.filter((row) => row.item.copy);
  return {
    done: copied.filter((row) => row.item.audio).length,
    total: copied.length,
    failed: copied.filter((row) => !row.item.audio && row.failure).length,
  };
}

// again is the request that starts a job for pieces of the title or kept file a place
// holder names, as it was first asked for.
function again(copy: Copy, loudnorm: boolean, pieces: string[]): BuilderCopyRequest {
  return {
    service: copy.service,
    item: copy.item,
    media: copy.media ?? 0,
    tempo: fromFile(copy) ? (copy.tempo ?? 100) : 0,
    layout: copy.layout,
    target: copy.target ?? 0,
    loudnorm,
    pieces,
  };
}

export class CopyQueue {
  #polls = new SvelteSet<string>(); // jobs being followed
  #closed = false;

  constructor(readonly host: CopyHost) {}

  #pending(job: string): CopyRow[] {
    return this.host.rows().filter((row) => row.item.copy?.job === job && !row.item.audio);
  }

  // followAll follows every job the draft is still waiting for.
  followAll(): void {
    for (const row of this.host.rows())
      if (row.item.copy && !row.item.audio && !row.failure) this.follow(row.item.copy.job);
  }

  // follow asks how a job stands until none of its pieces in the draft is waiting.
  follow(job: string): void {
    if (this.#polls.has(job) || this.#closed) return;
    this.#polls.add(job);
    const tick = async (): Promise<void> => {
      if (this.#closed) return;
      try {
        this.#apply(await getCopy(job));
      } catch (e) {
        if (e instanceof BuilderError && e.code === "copy_unknown") this.#interrupted(job);
      }
      if (this.#pending(job).some((row) => !row.failure)) setTimeout(() => void tick(), POLL_DELAY);
      else this.#polls.delete(job);
    };
    void tick();
  }

  #apply(job: BuilderCopyJob): void {
    let changed = false;
    for (const row of this.#pending(job.id)) {
      const piece = job.pieces.find((p) => p.id === row.item.copy?.piece);
      if (!piece) continue;
      if (piece.state === "ready" && piece.audio) {
        row.item.audio = piece.audio;
        // Where a kept file was really cut: a cut moves to a pause.
        if (fromFile(row.item.copy) && piece.to > piece.from)
          Object.assign(row.item.copy, { from: piece.from, to: piece.to });
        row.failure = "";
        row.copyState = undefined;
        changed = true;
      } else if (piece.state === "failed") {
        row.failure = piece.error || "copy_interrupted";
        row.copyState = undefined;
      } else {
        row.failure = "";
        row.copyState = piece.state;
      }
    }
    if (changed) this.host.changed();
  }

  // A job the server does not know (it restarted) leaves its unfinished pieces to Try again.
  #interrupted(job: string): void {
    for (const row of this.#pending(job)) {
      row.failure = "copy_interrupted";
      row.copyState = undefined;
    }
  }

  // retry tries a failed piece again: in its job while the server still follows it, else in
  // a new job for every failed piece of that job, which reuses what was copied before.
  async retry(key: number): Promise<void> {
    const row = this.host.rows().find((r) => r.key === key),
      copy = row?.item.copy;
    if (!row || !copy) return;
    const failed = this.#pending(copy.job).filter((r) => r.failure),
      pieces = failed.map((r) => r.item.copy?.piece ?? "");
    for (const r of failed) {
      r.failure = "";
      r.copyState = "waiting";
    }
    try {
      try {
        await retryCopy(copy.job, pieces);
        this.follow(copy.job);
        return;
      } catch (e) {
        if (!(e instanceof BuilderError && e.code === "copy_unknown")) throw e;
      }
      const started = await startCopy(again(copy, row.item.loudnorm ?? false, pieces));
      for (const r of failed) if (r.item.copy) r.item.copy.job = started.id;
      this.host.changed();
      this.follow(started.id);
    } catch (e) {
      const code = e instanceof BuilderError ? e.code : "copy_interrupted";
      for (const r of failed) {
        r.failure = code;
        r.copyState = undefined;
      }
    }
  }

  // close stops following; the server carries on copying.
  close(): void {
    this.#closed = true;
  }
}
