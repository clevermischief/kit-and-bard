import { afterEach, describe, expect, it, vi } from "vitest";
import { decodeShortcuts, launchShortcut, shortcutEnabled } from "./player-shortcuts";
import { samplePlayers } from "./player-fixtures";
import type { PlayerView } from "./api/types.gen";

afterEach(() => vi.unstubAllGlobals());
const card = { id: "CardA", title: "Story", cover_url: "", observed_at: 1000 };
const detail = {
  card: {
    id: "CardA",
    title: "Story",
    cover_url: "",
    author: "",
    series: "",
    description: "",
    kind: "official",
    duration: null,
    added_at: null,
    changed_at: null,
    played_at: null,
  },
  chapters: [],
  metadata: [],
  contents_available: true,
  revision: "b".repeat(64),
};
function player(): PlayerView {
  const p = samplePlayers()[0];
  if (!p) throw new Error("missing fixture");
  return { ...p, id: "p", can_start_card: true, control_revision: "a".repeat(64) };
}

describe("quick launch", () => {
  it("rejects wrong player, repeated IDs, unsafe artwork and oversized lists", () => {
    expect(decodeShortcuts({ player_id: "p", pinned: [card], recent: [] }, "p").pinned).toEqual([
      card,
    ]);
    for (const input of [
      { player_id: "other", pinned: [card], recent: [] },
      { player_id: "p", pinned: [card, card], recent: [] },
      {
        player_id: "p",
        pinned: [{ ...card, cover_url: "https://foreign.test/pixel" }],
        recent: [],
      },
      { player_id: "p", pinned: Array(25).fill(card), recent: [] },
    ])
      expect(() => decodeShortcuts(input, "p")).toThrow();
    expect(shortcutEnabled({ ...player(), connection: "offline" })).toBe(false);
  });
  it("never dispatches if the player changes while metadata loads", async () => {
    const before = player();
    let current = before;
    const fetcher = vi.fn(() => {
      current = { ...before, control_revision: "c".repeat(64) };
      return Promise.resolve(new Response(JSON.stringify(detail)));
    });
    vi.stubGlobal("fetch", fetcher);
    await expect(
      launchShortcut({
        card,
        player: before,
        current: () => current,
        signal: new AbortController().signal,
        onsending: () => {},
      }),
    ).rejects.toThrow("player_changed");
    expect(fetcher).toHaveBeenCalledTimes(1);
  });
  it("sends only a whole-card start to the captured player and does not retry failure", async () => {
    const p = player();
    const fetcher = vi
      .fn()
      .mockResolvedValueOnce(new Response(JSON.stringify(detail)))
      .mockResolvedValueOnce(new Response("{}", { status: 409 }));
    vi.stubGlobal("fetch", fetcher);
    await expect(
      launchShortcut({
        card,
        player: p,
        current: () => p,
        signal: new AbortController().signal,
        onsending: () => {},
      }),
    ).rejects.toThrow("shortcut_unconfirmed");
    expect(fetcher).toHaveBeenCalledTimes(2);
    expect(fetcher.mock.calls[1]?.[0]).toBe("/api/v1/players/p/shortcuts/CardA/play");
    const init = fetcher.mock.calls[1]?.[1] as RequestInit;
    expect(JSON.parse(String(init.body))).toEqual({
      player_id: "p",
      control_revision: p.control_revision,
      detail_revision: detail.revision,
      chapter_key: "",
      track_key: "",
    });
  });
  it("does not start playback after the drawer is closed during preparation", async () => {
    const controller = new AbortController(),
      p = player();
    const fetcher = vi.fn(() => {
      controller.abort();
      return Promise.resolve(new Response(JSON.stringify(detail)));
    });
    vi.stubGlobal("fetch", fetcher);
    await expect(
      launchShortcut({
        card,
        player: p,
        current: () => p,
        signal: controller.signal,
        onsending: () => {},
      }),
    ).rejects.toThrow();
    expect(fetcher).toHaveBeenCalledTimes(1);
  });
});
