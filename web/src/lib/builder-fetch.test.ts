import { beforeEach, describe, expect, it, vi } from "vitest";
import type { BuilderFetch, StudioMediaItem } from "./api/types.gen";
import { BuilderError } from "./builder";
import { FetchQueue } from "./builder-fetch.svelte";

// The server's part is made up here: each fetch is held until the test lets it end.
interface Held {
  address: string;
  look: (job: BuilderFetch) => void;
  signal: AbortSignal | undefined;
  arrive: (item: StudioMediaItem) => void;
  fail: (error: unknown) => void;
}
let held: Held[] = [];
vi.mock("./web-fetch", () => ({
  fetchOnServer: (address: string, look: (job: BuilderFetch) => void, signal?: AbortSignal) =>
    new Promise<StudioMediaItem>((arrive, fail) => {
      held.push({ address, look, signal, arrive, fail });
    }),
}));

const kept = (id: number): StudioMediaItem => ({
  id,
  kind: "audio",
  url: `/api/v1/studio/media/${id}/file`,
  name: "Our Book.mp3",
  content_type: "audio/mpeg",
  bytes: 70000,
  created_at: 0,
  used_at: 0,
});
const seen = (over: Partial<BuilderFetch>): BuilderFetch => ({
  id: "f1",
  state: "fetching",
  name: "",
  received: 0,
  total: 0,
  media: 0,
  error: "",
  ...over,
});
const settle = () => new Promise((resolve) => setTimeout(resolve, 0));

describe("the files a draft has this server fetching", () => {
  beforeEach(() => {
    held = [];
  });

  it("says how far a fetch has got, and hands the file on when it arrives", async () => {
    const arrived: number[] = [];
    const queue = new FetchQueue((item) => arrived.push(item.id));
    queue.take("  https://archive.example/a.mp3 ");
    expect(queue.jobs).toMatchObject([
      { address: "https://archive.example/a.mp3", state: "waiting" },
    ]);
    held[0]?.look(seen({ name: "Our Book.mp3", received: 4096, total: 70000 }));
    expect(queue.jobs[0]).toMatchObject({
      name: "Our Book.mp3",
      state: "fetching",
      received: 4096,
      total: 70000,
    });
    held[0]?.arrive(kept(12));
    await settle();
    expect(queue.jobs).toEqual([]);
    expect(arrived).toEqual([12]);
  });

  it("keeps a fetch that failed, with its reason, to be tried again", async () => {
    const queue = new FetchQueue(() => undefined);
    queue.take("https://archive.example/a.mp3");
    held[0]?.look(seen({ name: "a.mp3", received: 10 }));
    held[0]?.fail(new BuilderError("fetch_stalled"));
    await settle();
    expect(queue.jobs).toMatchObject([{ state: "failed", error: "fetch_stalled" }]);
    const key = queue.jobs[0]?.key ?? 0;
    queue.retry(key);
    expect(queue.jobs).toMatchObject([{ state: "waiting", error: "", received: 0 }]);
    expect(held.map((h) => h.address)).toEqual([
      "https://archive.example/a.mp3",
      "https://archive.example/a.mp3",
    ]);
    held[1]?.fail(new Error("anything else"));
    await settle();
    expect(queue.jobs[0]).toMatchObject({ state: "failed", error: "request_failed" });
  });

  // Stop stops the server's fetch; closing the draft only stops following it.
  it("stops the one fetch the parent stops, and leaves the rest running when the draft closes", () => {
    const queue = new FetchQueue(() => undefined);
    queue.take("https://archive.example/one.mp3");
    queue.take("https://archive.example/two.mp3");
    queue.drop(queue.jobs[0]?.key ?? 0);
    expect(queue.jobs.map((job) => job.address)).toEqual(["https://archive.example/two.mp3"]);
    expect([held[0]?.signal?.aborted, held[0]?.signal?.reason]).toEqual([true, "stop"]);
    expect(held[1]?.signal?.aborted).toBe(false);
    queue.close();
    expect([held[1]?.signal?.aborted, held[1]?.signal?.reason]).toEqual([true, "leave"]);
  });
});
