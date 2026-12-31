import { describe, expect, it } from "vitest";
import type { BuilderLibraryCard } from "./api/types.gen";
import {
  decodeLibrary,
  fullness,
  matchingTracks,
  searchCards,
  trackItem,
  usable,
} from "./builder-library";

const limits = {
  tracks: 100,
  track_seconds: 3600,
  card_seconds: 18000,
  upload_bytes: 104857600,
  card_bytes: 524288000,
  title_max: 140,
  label_max: 12,
  max_items: 500,
};
const audio = {
  sha256: "abc",
  format: "opus",
  channels: "stereo",
  duration: 61.5,
  file_size: 10485760,
  loudnorm: false,
};
const track = (chapter: number, title: string, extra: object = {}) => ({
  chapter,
  chapter_key: String(chapter + 1).padStart(2, "0"),
  track_key: "01",
  chapter_title: title,
  label: String(chapter + 1),
  title,
  audio,
  stream_url: "",
  icon: "yoto:#i1",
  icon_url: "/api/v1/artwork/k1",
  ...extra,
});
function at<T>(list: T[], i: number): T {
  const value = list[i];
  if (value === undefined) throw new Error(`no item ${i}`);
  return value;
}
const card = (i: number): BuilderLibraryCard => at(decodeLibrary(raw).cards, i);

const raw = {
  indexing: false,
  indexed_at: 5,
  uploads: [{ audio, title: "Lullaby", source: "upload", source_card_id: "", added_at: 1 }],
  cards: [
    {
      id: "c1",
      title: "Bedtime Stories",
      cover_url: "/api/v1/artwork/c1",
      updated_at: 1,
      made_here: false,
      editable: true,
      revision_count: 0,
      changed_at: 0,
      has_draft: false,
      external_changes: false,
      archived: false,
      can_undo: false,
      chapters: 2,
      seconds: 123,
      bytes: 20971520,
      tracks: [track(0, "The Gruffalo"), track(1, "Room on the Broom")],
    },
    {
      id: "c2",
      title: "Radio",
      cover_url: "",
      updated_at: 1,
      made_here: true,
      editable: false,
      revision_count: 0,
      changed_at: 0,
      has_draft: false,
      external_changes: false,
      archived: false,
      can_undo: true,
      chapters: 1,
      seconds: 0,
      bytes: 0,
      tracks: [
        track(0, "Live", {
          audio: null,
          stream_url: "https://radio.example/live",
          icon: "",
          icon_url: "",
        }),
        track(0, "Broken", { audio: null }),
      ],
    },
  ],
};

describe("card library", () => {
  it("decodes cards and refuses images from other hosts", () => {
    const library = decodeLibrary(raw);
    expect(library.cards[0]?.tracks[1]?.title).toBe("Room on the Broom");
    expect(library.uploads[0]?.title).toBe("Lullaby");
    expect(() =>
      decodeLibrary({
        ...raw,
        cards: [{ ...raw.cards[0], cover_url: "https://tracker.example/x.png" }],
      }),
    ).toThrow();
    expect(() =>
      decodeLibrary({
        ...raw,
        cards: [
          {
            ...raw.cards[1],
            tracks: [track(0, "x", { stream_url: "javascript:alert(1)", audio: null })],
          },
        ],
      }),
    ).toThrow();
  });

  it("searches card, chapter and track titles as Library does", () => {
    const { cards } = decodeLibrary(raw);
    expect(searchCards(cards, "").length).toBe(2);
    expect(searchCards(cards, "bedtime").map((c) => c.id)).toEqual(["c1"]);
    expect(searchCards(cards, "gruffallo").map((c) => c.id)).toEqual(["c1"]); // one small typo
    expect(searchCards(cards, "broom").map((c) => c.id)).toEqual(["c1"]);
    expect([...matchingTracks(card(0), "broom")]).toEqual([1]);
  });

  it("measures a card against the limits and turns tracks into chapters", () => {
    expect(fullness(card(0), limits)).toEqual({
      tracks: 2,
      tracksMax: 100,
      seconds: 123,
      secondsMax: 18000,
      mb: 20,
      mbMax: 500,
    });
    const radio = card(1);
    expect(usable(at(radio.tracks, 1))).toBe(false);
    expect(trackItem(at(radio.tracks, 1))).toBeNull();
    expect(trackItem(at(radio.tracks, 0))).toEqual({
      title: "Live",
      stream: { url: "https://radio.example/live" },
    });
    expect(trackItem(at(card(0).tracks, 0))).toEqual({
      title: "The Gruffalo",
      icon: "yoto:#i1",
      audio,
    });
  });
});
