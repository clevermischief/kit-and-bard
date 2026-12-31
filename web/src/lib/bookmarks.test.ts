import { afterEach, describe, expect, it, vi } from "vitest";
import { bookmarkObserved, bookmarkSelection, decodeBookmark, launchBookmark } from "./bookmarks";
import { samplePlayers } from "./player-fixtures";
import type { CardDetail, PlayerView, Point } from "./api/types.gen";

afterEach(() => vi.unstubAllGlobals());
const point: Point = {
  id: "saved",
  card_id: "A",
  player_id: "old",
  player_name: "Other shelf",
  chapter_key: "c",
  track_key: "t",
  chapter_title: "Chapter",
  track_title: "Track",
  position: 123,
  observed_at: 1000,
};
const detail: CardDetail = {
  card: {
    id: "A",
    title: "Story",
    cover_url: "",
    author: "",
    series: "",
    description: "",
    kind: "official",
    duration: 300,
    added_at: null,
    changed_at: null,
    played_at: null,
  },
  revision: "b".repeat(64),
  contents_available: true,
  metadata: [],
  chapters: [
    {
      key: "c",
      title: "Chapter",
      icon_url: "",
      duration: 300,
      tracks: [{ key: "t", title: "Track", icon_url: "", duration: 300 }],
    },
  ],
};
function player(): PlayerView {
  const p = samplePlayers()[0];
  if (!p) throw new Error("fixture");
  return {
    ...p,
    id: "new",
    can_start_card: true,
    control_revision: "a".repeat(64),
    position_observed_at: 1000,
  };
}

describe("saved positions", () => {
  it("rejects wrong-card, malformed and excessive recovery points", () => {
    expect(
      decodeBookmark({ card_id: "A", enabled: true, revision: 1, points: [point] }, "A").points,
    ).toEqual([point]);
    for (const points of [
      [{ ...point, card_id: "Other" }],
      [{ ...point, position: -1 }],
      [point, point],
      Array(5).fill(point),
    ])
      expect(() =>
        decodeBookmark({ card_id: "A", enabled: true, revision: 1, points }, "A"),
      ).toThrow();
  });
  it("requires fresh exact-position evidence, not only matching card playback", () => {
    const attempt = {
      revision: "a".repeat(64),
      card: "A",
      chapter: "c",
      track: "t",
      seconds: 123,
      positionAt: 1000,
    };
    const reported = {
      ...player(),
      control_revision: "c".repeat(64),
      active_card_id: "A",
      active_chapter_key: "c",
      active_track_key: "t",
      position: 124,
    };
    expect(bookmarkObserved(reported, attempt)).toBe(false);
    expect(bookmarkObserved({ ...reported, position_observed_at: 2000 }, attempt)).toBe(true);
    expect(
      bookmarkObserved({ ...reported, position_observed_at: 2000, position: 0 }, attempt),
    ).toBe(false);
  });
  it("uses exact saved keys and explicit zero for restart; rejects streams and changed keys", () => {
    expect(bookmarkSelection(detail, point)).toEqual({ chapter: "c", track: "t", seconds: 123 });
    expect(bookmarkSelection(detail, null)).toEqual({ chapter: "c", track: "t", seconds: 0 });
    expect(bookmarkSelection(detail, { ...point, track_key: "changed" })).toBeNull();
    const stream = structuredClone(detail);
    if (stream.chapters[0]?.tracks[0]) stream.chapters[0].tracks[0].type = "stream";
    expect(bookmarkSelection(stream, point)).toBeNull();
  });
  it("sends bookmark identity to the server, never a caller-selected offset, without retries", async () => {
    const p = player();
    const fetcher = vi
      .fn()
      .mockResolvedValueOnce(new Response(JSON.stringify(detail)))
      .mockResolvedValueOnce(new Response("{}", { status: 409 }));
    vi.stubGlobal("fetch", fetcher);
    await expect(
      launchBookmark({
        cardID: "A",
        point,
        startOver: false,
        shortcut: true,
        player: p,
        current: () => p,
        signal: new AbortController().signal,
        onsending: () => {},
      }),
    ).rejects.toThrow();
    expect(fetcher).toHaveBeenCalledTimes(2);
    const init = fetcher.mock.calls[1]?.[1] as RequestInit;
    expect(JSON.parse(String(init.body))).toMatchObject({
      player_id: "new",
      point_id: "saved",
      observed_at: 1000,
      shortcut: true,
    });
    expect(String(init.body)).not.toContain("seconds");
  });
  it("does not dispatch after a physical change or closing during preparation", async () => {
    const p = player(),
      controller = new AbortController();
    let current: PlayerView | undefined = p;
    const fetcher = vi.fn(() => {
      current = undefined;
      return Promise.resolve(new Response(JSON.stringify(detail)));
    });
    vi.stubGlobal("fetch", fetcher);
    await expect(
      launchBookmark({
        cardID: "A",
        point,
        startOver: false,
        shortcut: false,
        player: p,
        current: () => current,
        signal: controller.signal,
        onsending: () => {},
      }),
    ).rejects.toThrow("player_changed");
    expect(fetcher).toHaveBeenCalledTimes(1);
    controller.abort();
    await expect(
      launchBookmark({
        cardID: "A",
        point,
        startOver: false,
        shortcut: false,
        player: p,
        current: () => p,
        signal: controller.signal,
        onsending: () => {},
      }),
    ).rejects.toThrow();
    expect(fetcher).toHaveBeenCalledTimes(2);
  });
});
