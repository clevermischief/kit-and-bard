import { beforeEach, describe, expect, it, vi } from "vitest";
import type {
  BuilderCopyPlanPiece,
  BuilderCopyRequest,
  BuilderLimits,
  Item,
} from "./api/types.gen";
import { addCopied, type CopiedTitle } from "./builder-copies.svelte";
import type { Row } from "./builder-session.svelte";
import { canAddTracks, type TrackHost } from "./builder-tracks";

const started: BuilderCopyRequest[] = [];
vi.mock("./copies", () => ({
  startCopy: (request: BuilderCopyRequest) => {
    started.push(request);
    return Promise.resolve({
      id: "job1",
      service: request.service,
      item: request.item,
      pieces: [],
    });
  },
  getCopy: () => Promise.reject(new Error("not followed here")),
  retryCopy: () => Promise.reject(new Error("not retried here")),
}));

function host(items: Item[], tracks = 100): TrackHost {
  let key = 1;
  const make = (item: Item): Row => ({
    key: key++,
    item,
    progress: null,
    failure: "",
    check: null,
    checking: false,
    webCheck: null,
    tracks: [],
  });
  const rows = items.map((item) => make(item));
  return {
    rows: () => rows,
    limits: () => ({ tracks, upload_bytes: 1 << 20 }) as BuilderLimits,
    row: (item: Item) => make(item),
    changed: () => {},
    pump: () => {},
  };
}

function piece(id: string, seconds: number): BuilderCopyPlanPiece {
  return { id, number: 1, title: id, parts: [1], of_part: [], start: 0, seconds, bytes: 0 };
}

// A book of three chapters laid out one chapter each, the middle one cut in two.
const title: CopiedTitle = {
  service: 1,
  item: "book",
  layout: "parts",
  target: 0,
  loudnorm: true,
  chapters: [
    { title: "One", tracks: [{ title: "One", piece: piece("p1", 60) }] },
    {
      title: "Two",
      tracks: [
        { title: "Two (1 of 2)", piece: piece("p2a", 60) },
        { title: "Two (2 of 2)", piece: piece("p2b", 60) },
      ],
    },
    { title: "Three", tracks: [{ title: "Three", piece: piece("p3", 60) }] },
  ],
};

function first(h: TrackHost): Row {
  const row = h.rows()[0];
  if (!row) throw new Error("no chapter");
  return row;
}

describe("copying a title into one chapter", () => {
  beforeEach(() => {
    started.length = 0;
  });

  it("makes every piece a track of that chapter, after its own audio", async () => {
    const h = host([
      {
        title: "Bedtime",
        audio: { sha256: "yoto:#a", format: "opus", duration: 30, file_size: 1, loudnorm: false },
      },
    ]);
    const row = first(h);
    expect(await addCopied(h, title, row.key)).toBe(true);
    expect(started[0]?.pieces).toEqual(["p1", "p2a", "p2b", "p3"]);
    expect(h.rows()).toHaveLength(1);
    expect(row.item.tracks?.map((t) => t.title)).toEqual([
      "Bedtime",
      "One",
      "Two (1 of 2)",
      "Two (2 of 2)",
      "Three",
    ]);
    expect(row.item.tracks?.[2]?.copy).toMatchObject({
      job: "job1",
      piece: "p2a",
      layout: "parts",
    });
    expect(row.item.tracks?.[1]?.loudnorm).toBe(true);
    expect(row.tracks.map((t) => t.item)).toEqual(row.item.tracks);
  });

  it("refuses a title with more pieces than the chapter has room for, before copying", async () => {
    const h = host(
      [
        {
          title: "Full",
          audio: { sha256: "yoto:#a", format: "opus", duration: 30, file_size: 1, loudnorm: false },
        },
      ],
      4,
    );
    expect(await addCopied(h, title, first(h).key)).toBe(false);
    expect(started).toHaveLength(0);
  });

  it("adds new chapters when no chapter is given", async () => {
    const h = host([]);
    expect(await addCopied(h, title)).toBe(true);
    expect(h.rows().map((r) => r.item.title)).toEqual(["One", "Two", "Three"]);
    expect(h.rows()[1]?.tracks).toHaveLength(2);
  });

  it("takes no tracks while a chapter's own copied piece is on its way, and keeps where it came from after", async () => {
    const copy = { job: "j", service: 1, item: "book", piece: "p0", layout: "whole", seconds: 60 };
    const h = host([{ title: "Waiting", copy }]);
    const row = first(h);
    expect(canAddTracks(row)).toBe(false);
    expect(await addCopied(h, title, row.key)).toBe(false);
    row.item.audio = {
      sha256: "yoto:#b",
      format: "opus",
      duration: 60,
      file_size: 1,
      loudnorm: false,
    };
    expect(await addCopied(h, title, row.key)).toBe(true);
    expect(row.item.copy).toBeUndefined();
    expect(row.item.tracks?.[0]).toMatchObject({ title: "Waiting", copy });
  });
});
