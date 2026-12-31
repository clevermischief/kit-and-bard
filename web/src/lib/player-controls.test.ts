import { afterEach, describe, expect, it, vi } from "vitest";
import type { PlayerView } from "./api/types.gen";
import {
  controlEnabled,
  controlObserved,
  pendingControl,
  sendPlayerControl,
  PlayerCommandError,
} from "./player-controls";
import { decodePlayers } from "./players";

afterEach(() => vi.unstubAllGlobals());

function player(changes: Partial<PlayerView> = {}): PlayerView {
  return {
    active_card_id: "",
    active_chapter_key: "",
    active_track_key: "",
    can_start_card: false,
    stream: false,
    streaming_since: 0,
    shell_colour: "",
    chapter_title: "",
    chapter_number: 0,
    chapter_label: "",
    cover_url: "",
    icon_url: "",
    slot_card_title: "",
    slot_cover_url: "",
    card_inserted: false,
    position: null,
    duration: null,
    id: "invented",
    name: "Shelf",
    model: "minie",
    connection: "online",
    playback: "playing",
    card_presence: "physical",
    card_title: "Invented story",
    last_card: "Invented story",
    track_title: "Chapter one",
    battery: 42,
    charging: false,
    can_control_light: false,
    sleep_timer_active: null,
    sleep_timer_seconds: null,
    sleep_timer_observed_at: 0,
    volume: 50,
    observed_at: 1800000000000,
    control_revision: "a".repeat(64),
    can_control_playback: true,
    can_refresh: true,
    volume_step: 8,
    volume_max: null,
    day_mode: null,
    day_night: null,
    session: null,
    ...changes,
  };
}

describe("guarded player controls", () => {
  it("gates fresh playback and volume while allowing an explicit check", () => {
    expect(controlEnabled(player(), "pause")).toBe(true);
    expect(controlEnabled(player(), "resume")).toBe(false);
    expect(controlEnabled(player({ playback: "paused" }), "resume")).toBe(true);
    expect(controlEnabled(player({ volume_step: 16 }), "volume_up")).toBe(false);
    expect(controlEnabled(player({ volume_step: 11, volume_max: 11 }), "volume_up")).toBe(false);
    expect(controlEnabled(player({ volume_step: 10, volume_max: 11 }), "volume_up")).toBe(true);
    expect(controlEnabled(player({ volume_step: 0 }), "volume_down")).toBe(false);
    expect(controlEnabled(player({ volume_step: null }), "volume_up")).toBe(false);
    expect(controlEnabled(player({ can_control_playback: false }), "pause")).toBe(false);
    expect(controlEnabled(player({ connection: "offline", control_revision: "" }), "pause")).toBe(
      false,
    );
    expect(controlEnabled(player({ connection: "offline", control_revision: "" }), "refresh")).toBe(
      true,
    );
  });

  it("confirms queued volume taps when the player reaches or passes each target", () => {
    const first = pendingControl(player(), "volume_up", 1);
    const second = pendingControl(player({ volume_step: first.targetStep }), "volume_up", 2);
    expect(second.targetStep).toBe(10);
    const reported = player({ control_revision: "b".repeat(64), volume_step: 10 });
    expect(controlObserved(reported, first)).toBe(true);
    expect(controlObserved(reported, second)).toBe(true);
    expect(
      controlObserved(player({ control_revision: "b".repeat(64), volume_step: 9 }), second),
    ).toBe(false);
    const down = pendingControl(player(), "volume_down", 3);
    expect(
      controlObserved(player({ control_revision: "b".repeat(64), volume_step: 6 }), down),
    ).toBe(true);
  });

  it("requires a new observation matching the requested state", () => {
    const before = player();
    const pending = pendingControl(before, "pause", 1);
    expect(controlObserved(before, pending)).toBe(false);
    expect(controlObserved(player({ card_title: "Renamed metadata" }), pending)).toBe(false);
    expect(
      controlObserved(player({ control_revision: "b".repeat(64), playback: "paused" }), pending),
    ).toBe(true);
    expect(controlObserved(player({ connection: "offline", control_revision: "" }), pending)).toBe(
      false,
    );
    const volume = pendingControl(before, "volume_up", 2);
    expect(volume.targetStep).toBe(9);
    expect(
      controlObserved(player({ control_revision: "b".repeat(64), volume_step: 8 }), volume),
    ).toBe(false);
    expect(
      controlObserved(player({ control_revision: "b".repeat(64), volume_step: 9 }), volume),
    ).toBe(true);
    const check = pendingControl(
      player({ connection: "offline", control_revision: "" }),
      "refresh",
      3,
    );
    expect(controlObserved(player(), check)).toBe(false); // ACK restored connectivity, not data.
    expect(controlObserved(player({ observed_at: before.observed_at + 1 }), check)).toBe(true);
  });

  it("never treats malformed capability fields as actionable state", () => {
    for (const changes of [
      { volume_step: 17 },
      { volume_step: 1.5 },
      { control_revision: "bad" },
      { control_revision: "" },
      { can_control_playback: "yes" },
      { can_refresh: 1 },
      { connection: "offline" },
    ]) {
      expect(() =>
        decodePlayers({ status: "ready", players: [{ ...player(), ...changes }] }),
      ).toThrow();
    }
  });

  it("confirms a timer only from a new matching timer report, never an ACK or metadata", () => {
    const before = player({
      sleep_timer_active: true,
      sleep_timer_seconds: 300,
      sleep_timer_observed_at: 1000,
    });
    const pending = pendingControl(before, "sleep_timer", 1, { seconds: 900 });
    const revision = { control_revision: "b".repeat(64) };
    expect(controlObserved({ ...before, ...revision }, pending)).toBe(false);
    expect(
      controlObserved({ ...before, ...revision, sleep_timer_observed_at: 2000 }, pending),
    ).toBe(false);
    expect(
      controlObserved(
        { ...before, ...revision, sleep_timer_observed_at: 2000, sleep_timer_seconds: 899 },
        pending,
      ),
    ).toBe(true);
    const cancel = pendingControl(before, "sleep_timer", 2, { seconds: 0 });
    expect(
      controlObserved(
        {
          ...before,
          ...revision,
          sleep_timer_observed_at: 2000,
          sleep_timer_active: false,
          sleep_timer_seconds: null,
        },
        cancel,
      ),
    ).toBe(true);
    const light = player({ model: "v3", can_control_light: true });
    expect(controlEnabled(light, "night_light")).toBe(true);
    expect(controlEnabled(player({ can_control_light: true }), "night_light")).toBe(false);
    expect(
      controlObserved({ ...light, ...revision }, pendingControl(light, "night_light", 3)),
    ).toBe(false);
  });

  it("sends one request with a guard and no arbitrary volume target or retry", async () => {
    const fetcher = vi.fn().mockResolvedValue(new Response('{"status":"sent"}', { status: 202 }));
    vi.stubGlobal("fetch", fetcher);
    const signal = new AbortController().signal;
    await expect(sendPlayerControl(player(), "volume_up", signal)).resolves.toEqual({
      status: "sent",
    });
    expect(fetcher).toHaveBeenCalledWith(
      "/api/v1/players/invented/commands",
      expect.objectContaining({
        method: "POST",
        signal,
        credentials: "same-origin",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ action: "volume_up", control_revision: "a".repeat(64) }),
      }),
    );
    expect(fetcher).toHaveBeenCalledOnce();
    fetcher.mockResolvedValue(new Response("{}", { status: 503 }));
    await expect(sendPlayerControl(player(), "pause", signal)).rejects.toBeInstanceOf(
      PlayerCommandError,
    );
    expect(fetcher).toHaveBeenCalledTimes(2);
  });
});

describe("the volume picker", () => {
  it("confirms an exact volume only when the player reports that level", () => {
    expect(controlEnabled(player({ volume_step: null }), "volume_set")).toBe(false);
    const set = pendingControl(player(), "volume_set", 4, { level: 3 });
    expect(set.targetStep).toBe(3);
    expect(controlObserved(player({ control_revision: "b".repeat(64), volume_step: 3 }), set)).toBe(
      true,
    );
    expect(controlObserved(player({ control_revision: "b".repeat(64), volume_step: 2 }), set)).toBe(
      false,
    );
  });
});
