import { afterEach, describe, expect, it, vi } from "vitest";
import type { PlayerView } from "./api/types.gen";
import { samplePlayers } from "./player-fixtures";
import {
  decodeNavigation,
  navigationEnabled,
  seekSeconds,
  sendNavigation,
  skipTarget,
} from "./player-navigation";
import { controlObserved, pendingControl } from "./player-controls";

function player(changes: Partial<PlayerView> = {}): PlayerView {
  const sample = samplePlayers()[0];
  if (!sample) throw new Error("missing sample");
  return {
    ...sample,
    active_card_id: "A",
    active_chapter_key: "current",
    active_track_key: "one",
    can_control_playback: true,
    can_start_card: true,
    control_revision: "a".repeat(64),
    duration: 120,
    position: 10,
    position_observed_at: 1000,
    ...changes,
  };
}
const target = {
  status: "sent",
  card_id: "A",
  chapter_key: "next",
  track_key: "first",
  seconds: null,
};
afterEach(() => vi.unstubAllGlobals());

describe("player chapter navigation and seeking", () => {
  it("skips relative to the last report, advanced only while playing", () => {
    expect(skipTarget(player({ playback: "paused" }), 15, 99000)).toBe(25);
    expect(skipTarget(player({ playback: "paused" }), -15, 99000)).toBe(0);
    expect(skipTarget(player({ playback: "playing" }), 15, 6000)).toBe(30);
    expect(skipTarget(player({ playback: "playing" }), 15, 1000 + 600000)).toBe(85);
    expect(skipTarget(player({ playback: "paused", position: 110 }), 15, 0)).toBe(119);
    expect(skipTarget(player({ position: null }), 15, 0)).toBeNull();
    expect(skipTarget(player({ duration: null }), 15, 0)).toBeNull();
  });

  it("requires current active selection and limits explicit positions", () => {
    expect(navigationEnabled(player(), "chapter_next")).toBe(true);
    for (const changes of [
      { connection: "offline" },
      { active_chapter_key: "" },
      { can_control_playback: false },
      { card_presence: "alarm" },
    ]) {
      expect(navigationEnabled(player(changes), "chapter_next")).toBe(false);
    }
    expect(navigationEnabled(player({ duration: null }), "seek")).toBe(false);
    expect(seekSeconds("0:00")).toBe(0);
    expect(seekSeconds("2:30")).toBe(150);
    for (const value of ["", "2:60", "-1:00", "1.5:00", "1000000:00"])
      expect(seekSeconds(value)).toBeNull();
  });
  it("confirms only the exact reported chapter and fresh seek position", () => {
    const before = player();
    const pending = {
      ...pendingControl(before, "chapter_next", 1),
      navigation: decodeNavigation(target, before, null),
    };
    expect(controlObserved(before, pending)).toBe(false);
    expect(
      controlObserved(
        player({ control_revision: "b".repeat(64), active_chapter_key: "next" }),
        pending,
      ),
    ).toBe(false);
    expect(
      controlObserved(
        player({
          control_revision: "b".repeat(64),
          active_chapter_key: "next",
          active_track_key: "first",
        }),
        pending,
      ),
    ).toBe(true);
    const seeking = {
      ...pendingControl(before, "seek", 2, { seconds: 30 }),
      navigation: { ...pending.navigation, chapter_key: "current", track_key: "one", seconds: 30 },
    };
    expect(
      controlObserved(player({ control_revision: "b".repeat(64), position: 30 }), seeking),
    ).toBe(false);
    expect(
      controlObserved(
        player({ control_revision: "b".repeat(64), position: 30, position_observed_at: 2000 }),
        seeking,
      ),
    ).toBe(true);
    expect(
      controlObserved(
        player({ control_revision: "b".repeat(64), position: 80, position_observed_at: 2000 }),
        seeking,
      ),
    ).toBe(false);
  });
  it("preserves the clicked guard, accepts sent only and distinguishes boundaries", async () => {
    const fetcher = vi
      .fn()
      .mockResolvedValue(new Response(JSON.stringify(target), { status: 202 }));
    vi.stubGlobal("fetch", fetcher);
    await sendNavigation(player(), "chapter_next", new AbortController().signal);
    expect(fetcher).toHaveBeenCalledWith(
      expect.stringMatching(/\/navigate$/),
      expect.objectContaining({
        method: "POST",
        body: JSON.stringify({ action: "next", control_revision: "a".repeat(64) }),
      }),
    );
    for (const change of [
      { chapter_key: "current" },
      { card_id: "B" },
      { track_key: "" },
      { seconds: 0 },
      { status: "done" },
    ])
      expect(() => decodeNavigation({ ...target, ...change }, player(), null)).toThrow();
    fetcher.mockResolvedValue(
      new Response('{"error":"chapter_or_position_unavailable"}', { status: 409 }),
    );
    await expect(
      sendNavigation(player(), "chapter_previous", new AbortController().signal),
    ).rejects.toThrow("navigation_unavailable");
  });
  it("accepts Previous restarting the track or going back a track in the chapter", () => {
    const restart = { ...target, chapter_key: "current", track_key: "one", seconds: 0 };
    expect(decodeNavigation(restart, player(), null, true).seconds).toBe(0);
    expect(
      decodeNavigation(
        { ...target, chapter_key: "current", track_key: "zero" },
        player(),
        null,
        true,
      ).track_key,
    ).toBe("zero");
    expect(() => decodeNavigation(restart, player(), null)).toThrow();
    expect(() =>
      decodeNavigation({ ...restart, track_key: "zero" }, player(), null, true),
    ).toThrow();
    expect(() =>
      decodeNavigation(
        { ...target, chapter_key: "current", track_key: "one" },
        player(),
        null,
        true,
      ),
    ).toThrow();
  });
});
