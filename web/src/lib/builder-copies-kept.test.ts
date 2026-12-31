import { beforeEach, describe, expect, it, vi } from "vitest";
import type { BuilderCopyJob, BuilderCopyRequest, Item } from "./api/types.gen";
import {
  copiedItems,
  CopyQueue,
  startCopied,
  type CopiedTitle,
  type CopyRow,
} from "./builder-copies.svelte";

const started: BuilderCopyRequest[] = [];
let job: BuilderCopyJob;
vi.mock("./copies", async () => {
  const { BuilderError } = await import("./builder");
  return {
    startCopy: (request: BuilderCopyRequest) => {
      started.push(request);
      return Promise.resolve({
        id: "job2",
        service: 0,
        item: "",
        media: request.media,
        pieces: [],
      });
    },
    getCopy: () => Promise.resolve(job),
    // The server restarted: it no longer knows the job.
    retryCopy: () => Promise.reject(new BuilderError("copy_unknown")),
  };
});

const audio = {
  sha256: "a".repeat(64),
  format: "mp3",
  duration: 3200,
  file_size: 1,
  loudnorm: false,
};

// Our Book.m4a is 3 h 20 min. A quarter faster it is cut into three pieces of 4000 s of the
// file, each of which plays for 3200 s.
function book(tempo: number): CopiedTitle {
  const plays = (4000 * 100) / tempo;
  return {
    service: 0,
    item: "",
    layout: "parts",
    target: 0,
    loudnorm: false,
    kept: { media: 7, name: "Our Book.m4a", tempo },
    chapters: [0, 4000, 8000].map((start, i) => {
      const title = `Our Book, part ${i + 1}`;
      const piece = {
        id: `pc-${i + 1}`,
        number: i + 1,
        title: "",
        parts: [],
        of_part: [],
        start,
        seconds: plays,
        bytes: 76800000,
      };
      return { title, tracks: [{ title, piece }] };
    }),
  };
}

function rows(items: Item[]): CopyRow[] {
  return items.map((item, i) => ({ key: i + 1, item, failure: "" }));
}

describe("chapters made from a kept file", () => {
  beforeEach(() => {
    started.length = 0;
  });

  it("record the file, the stretch of it and the speed, and how long each plays", () => {
    const items = copiedItems(book(125), "job1");
    expect(items.map((item) => item.title)).toEqual([
      "Our Book, part 1",
      "Our Book, part 2",
      "Our Book, part 3",
    ]);
    expect(items[1]?.copy).toEqual({
      job: "job1",
      service: 0,
      item: "",
      piece: "pc-2",
      layout: "parts",
      seconds: 3200,
      bytes: 76800000,
      media: 7,
      name: "Our Book.m4a",
      from: 4000,
      to: 8000,
      tempo: 125,
    });
  });

  it("record no speed when the audio is as recorded", () => {
    const copy = copiedItems(book(100), "job1")[2]?.copy;
    expect(copy?.tempo).toBeUndefined();
    expect([copy?.from, copy?.to, copy?.seconds]).toEqual([8000, 12000, 4000]);
  });

  it("ask the server for the kept file at that speed, naming no service", async () => {
    await startCopied(book(125));
    expect(started).toEqual([
      {
        service: 0,
        item: "",
        media: 7,
        tempo: 125,
        layout: "parts",
        target: 0,
        loudnorm: false,
        pieces: ["pc-1", "pc-2", "pc-3"],
      },
    ]);
  });

  it("take where the server really cut the file once a piece is ready", async () => {
    const mine = rows(copiedItems(book(125), "job1"));
    const queue = new CopyQueue({ rows: () => mine, changed: () => {} });
    // The first cut moved 12.5 s on, to a pause. The other pieces are still being made.
    job = {
      id: "job1",
      service: 0,
      item: "",
      media: 7,
      pieces: [
        { id: "pc-1", number: 1, title: "", state: "ready", audio, error: "", from: 0, to: 4012.5 },
        {
          id: "pc-2",
          number: 2,
          title: "",
          state: "copying",
          audio: null,
          error: "",
          from: 0,
          to: 0,
        },
        {
          id: "pc-3",
          number: 3,
          title: "",
          state: "failed",
          audio: null,
          error: "copy_kept_gone",
          from: 0,
          to: 0,
        },
      ],
    };
    queue.follow("job1");
    await vi.waitFor(() => expect(mine[0]?.item.audio).toEqual(audio));
    queue.close();
    expect([mine[0]?.item.copy?.from, mine[0]?.item.copy?.to]).toEqual([0, 4012.5]);
    expect([mine[1]?.item.copy?.from, mine[1]?.item.copy?.to]).toEqual([4000, 8000]);
    expect(mine[1]?.copyState).toBe("copying");
    expect(mine[2]?.failure).toBe("copy_kept_gone");
  });

  it("start a failed piece again from the same file at the same speed after a restart", async () => {
    const mine = rows(copiedItems(book(110), "job1"));
    const [, second] = mine;
    if (!second) throw new Error("no second chapter");
    second.failure = "copy_interrupted";
    job = { id: "job2", service: 0, item: "", media: 7, pieces: [] };
    const queue = new CopyQueue({ rows: () => mine, changed: () => {} });
    await queue.retry(second.key);
    queue.close();
    expect(started).toEqual([
      {
        service: 0,
        item: "",
        media: 7,
        tempo: 110,
        layout: "parts",
        target: 0,
        loudnorm: false,
        pieces: ["pc-2"],
      },
    ]);
    expect(second.item.copy?.job).toBe("job2");
  });
});
