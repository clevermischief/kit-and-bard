import { beforeEach, describe, expect, it, vi } from "vitest";
import type { BuilderLimits, StudioMediaItem } from "./api/types.gen";
import { BuilderError } from "./builder";
import { draftSeconds, FitQueue } from "./builder-fit.svelte";
import type { Row } from "./builder-tracks";

// The server's part is made up here: how long the browser reads each file to be, and what
// keeping a file answers.
const lengths: Record<string, number | null> = {};
let keep: (file: File, signal?: AbortSignal) => Promise<StudioMediaItem>;
vi.mock("./kept-audio", () => ({
  localSeconds: (file: File) => Promise.resolve(lengths[file.name] ?? null),
  keepAudio: (file: File, progress: (fraction: number) => void, signal?: AbortSignal) => {
    progress(0.5);
    return keep(file, signal);
  },
}));

const MB = 1 << 20;
const limits = { upload_bytes: 100 * MB, track_seconds: 3600 } as BuilderLimits;

function file(name: string, type: string, size: number, seconds: number | null = null): File {
  const made = new File(["x"], name, { type });
  Object.defineProperty(made, "size", { value: size });
  lengths[name] = seconds;
  return made;
}

const kept = (id: number, name: string): StudioMediaItem => ({
  id,
  kind: "audio",
  url: `/api/v1/studio/media/${id}/file`,
  name,
  content_type: "audio/mp4",
  bytes: 1,
  created_at: 0,
  used_at: 0,
});

describe("files that must be made to fit a card", () => {
  beforeEach(() => {
    keep = (f) => Promise.resolve(kept(7, f.name));
  });

  // Yoto takes files up to 100 MB and tracks up to an hour.
  it("takes the files too long or too big for one track, and leaves the rest alone", async () => {
    const queue = new FitQueue();
    const picked = [
      file("short.mp3", "audio/mpeg", 5 * MB, 600),
      file("book.m4b", "audio/mp4", 80 * MB, 4000),
      file("huge.wav", "audio/wav", 150 * MB), // too big, whatever its length
      file("unknown.ogg", "audio/ogg", 50 * MB), // the browser could not read its length
      file("just an hour.mp3", "audio/mpeg", 60 * MB, 3600.4),
      file("album.zip", "application/zip", 150 * MB), // opened as before
      file("film.mp4", "video/mp4", 150 * MB), // refused as before, not kept
    ];
    const { plain, big } = await queue.sort(picked, limits);
    expect(big.map((f) => f.name)).toEqual(["book.m4b", "huge.wav"]);
    expect(plain.map((f) => f.name)).toEqual([
      "short.mp3",
      "unknown.ogg",
      "just an hour.mp3",
      "album.zip",
      "film.mp4",
    ]);
  });

  it("keeps a file in Studio files, then offers it to be looked over", async () => {
    const queue = new FitQueue();
    let done: (item: StudioMediaItem) => void = () => {};
    keep = () => new Promise((resolve) => (done = resolve));
    queue.take([file("book.m4b", "audio/mp4", 80 * MB, 4000)], 12);
    expect(queue.jobs).toMatchObject([
      { name: "book.m4b", state: "keeping", progress: 0.5, replaces: 12 },
    ]);
    expect(queue.current).toBeUndefined();
    done(kept(7, "book.m4b"));
    await vi.waitFor(() => expect(queue.current?.media?.id).toBe(7));
    expect(queue.current).toMatchObject({ state: "kept", progress: 1, replaces: 12 });
    queue.drop(queue.current?.key ?? 0);
    expect(queue.jobs).toEqual([]);
  });

  it("says why a file could not be kept, and keeps it again when asked", async () => {
    const queue = new FitQueue();
    keep = () => Promise.reject(new BuilderError("media_full"));
    queue.take([file("book.m4b", "audio/mp4", 80 * MB, 4000)]);
    await vi.waitFor(() => expect(queue.jobs[0]?.state).toBe("failed"));
    const key = queue.jobs[0]?.key ?? 0;
    expect(queue.jobs[0]?.error).toBe("media_full");
    expect(queue.canRetry(key)).toBe(true);
    keep = (f) => Promise.resolve(kept(9, f.name));
    queue.retry(key);
    await vi.waitFor(() => expect(queue.current?.media?.id).toBe(9));
    expect(queue.canRetry(key)).toBe(false); // kept: the page lets its copy go
  });

  it("stops a file that is let go while it is being kept", () => {
    const queue = new FitQueue();
    let signal: AbortSignal | undefined;
    keep = (_f, s) => {
      signal = s;
      return new Promise(() => {});
    };
    queue.take([file("book.m4b", "audio/mp4", 80 * MB, 4000)]);
    queue.drop(queue.jobs[0]?.key ?? 0);
    expect(signal?.aborted).toBe(true);
    expect(queue.jobs).toEqual([]);
  });

  it("offers a file already in Studio files without keeping it again", () => {
    const queue = new FitQueue();
    keep = () => Promise.reject(new Error("kept twice"));
    queue.takeKept(kept(4, "Our Book.m4a"));
    expect(queue.current).toMatchObject({ name: "Our Book.m4a", state: "kept", replaces: 0 });
    expect(queue.current?.media?.id).toBe(4);
  });
});

// A draft of ten minutes ready, five minutes on its way, a chapter of two tracks of 100 s
// and 200 s, and a stream: 1200 s in all, and 600 s without the first chapter.
describe("draftSeconds", () => {
  const row = (key: number, item: object, tracks: Row[] = []): Row =>
    ({ key, item: { title: "", ...item }, tracks, failure: "" }) as Row;
  const audio = (duration: number) => ({ audio: { duration } });
  const rows = [
    row(1, audio(600)),
    row(2, { copy: { seconds: 300 } }),
    row(3, {}, [row(31, audio(100)), row(32, audio(200))]),
    row(4, { stream: { url: "https://radio.example/live" } }),
  ];

  it("adds up what is known of each chapter", () => {
    expect(draftSeconds(rows)).toBe(1200);
    expect(draftSeconds(rows, 1)).toBe(600);
  });
});
