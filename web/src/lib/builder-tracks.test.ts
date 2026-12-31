import { describe, expect, it } from "vitest";
import type { BuilderLimits, Item } from "./api/types.gen";
import type { Row } from "./builder-session.svelte";
import {
  addTrackStream,
  canAddTracks,
  chapterOf,
  moveTrack,
  removeTrack,
  type TrackHost,
} from "./builder-tracks";

function host(items: Item[]): TrackHost & { saved: number } {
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
  const h = {
    saved: 0,
    rows: () => rows,
    limits: () => ({ tracks: 100, upload_bytes: 1 << 20 }) as BuilderLimits,
    row: (item: Item) => make(item),
    changed: () => {
      h.saved++;
    },
    pump: () => {},
  };
  return h;
}

function at<T>(list: readonly T[] | undefined, i: number): T {
  const value = list?.[i];
  if (value === undefined) throw new Error(`nothing at ${i}`);
  return value;
}

describe("a chapter's tracks", () => {
  it("turns a new chapter's own stream into its first track", () => {
    const h = host([
      {
        title: "Remote",
        icon: "yoto:#c",
        stream: { url: "https://bridge.test/resume.mp3", format: "mp3" },
      },
    ]);
    const row = at(h.rows(), 0);
    addTrackStream(h, row.key);
    expect(row.item.stream).toBeUndefined();
    expect(row.item.icon).toBe("yoto:#c");
    expect(row.item.tracks).toEqual([
      { title: "Remote", stream: { url: "https://bridge.test/resume.mp3", format: "mp3" } },
      { title: "", stream: { url: "" } },
    ]);
    expect(row.tracks.map((t) => t.item)).toEqual(row.item.tracks);
    expect(chapterOf(h.rows(), at(row.tracks, 1).key)).toBe(row);
  });

  it("turns an edited chapter's own track into a keyed first track", () => {
    const h = host([
      {
        title: "Old",
        chapter: "02",
        track: "01",
        audio: { sha256: "a", format: "mp3", duration: 60, file_size: 10, loudnorm: false },
      },
    ]);
    const row = at(h.rows(), 0);
    addTrackStream(h, row.key);
    expect(row.item.audio).toBeUndefined();
    expect(row.item.track).toBeUndefined();
    expect(row.item.tracks).toEqual([
      { title: "Old", key: "01", kept: { tracks: 1, seconds: 60, bytes: 10 } },
      { title: "", stream: { url: "" } },
    ]);
  });

  it("leaves a kept chapter without a track key as it is", () => {
    const h = host([{ title: "Old", chapter: "02", kept: { tracks: 1, seconds: 60, bytes: 10 } }]);
    expect(canAddTracks(at(h.rows(), 0))).toBe(false);
  });

  it("moves and removes tracks in the draft and the rows together", () => {
    const h = host([{ title: "Remote", tracks: [] }]);
    const row = at(h.rows(), 0);
    addTrackStream(h, row.key);
    addTrackStream(h, row.key);
    at(row.item.tracks, 0).title = "A";
    at(row.item.tracks, 1).title = "B";
    moveTrack(h, at(row.tracks, 0).key, 1);
    expect((row.item.tracks ?? []).map((t) => t.title)).toEqual(["B", "A"]);
    expect(row.tracks.map((t) => t.item.title)).toEqual(["B", "A"]);
    removeTrack(h, at(row.tracks, 0).key);
    expect((row.item.tracks ?? []).map((t) => t.title)).toEqual(["A"]);
    removeTrack(h, at(row.tracks, 0).key);
    expect(row.item.tracks).toBeUndefined();
  });

  it("waits for a chapter's own file before taking tracks", () => {
    const h = host([{ title: "Song", upload: "u1" }]);
    expect(canAddTracks(at(h.rows(), 0))).toBe(false);
    addTrackStream(h, at(h.rows(), 0).key);
    expect(at(h.rows(), 0).item.tracks).toBeUndefined();
  });
});
