import { describe, expect, it } from "vitest";
import { decodePlayers, displayedCard } from "./players";
import type { PlayerView } from "./api/types.gen";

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
    id: "sample",
    name: "Player",
    model: "minie",
    connection: "online",
    playback: "playing",
    card_presence: "physical",
    card_title: "Current",
    last_card: "Previous",
    track_title: "Track",
    battery: 0,
    charging: false,
    volume: 0,
    observed_at: 1,
    control_revision: "",
    can_control_playback: false,
    can_refresh: false,
    volume_step: null,
    volume_max: null,
    day_mode: null,
    day_night: null,
    can_control_light: false,
    sleep_timer_active: null,
    sleep_timer_seconds: null,
    sleep_timer_observed_at: 0,
    session: null,
    ...changes,
  };
}

describe("player projection boundaries", () => {
  it("separates the saved limiter from a fresh headphone connection", () => {
    const read = (changes: Partial<PlayerView>) =>
      decodePlayers({ status: "ready", players: [player(changes)] }).players[0];
    expect(read({ headphone_connection: "both", headphone_volume_limited: false })).toMatchObject({
      headphone_connection: "both",
      headphone_volume_limited: false,
    });
    expect(read({})).toMatchObject({ headphone_connection: "", headphone_volume_limited: null });
    expect(
      read({
        connection: "offline",
        headphone_connection: "wired",
        headphone_volume_limited: true,
      }),
    ).toMatchObject({ headphone_connection: "", headphone_volume_limited: true });
  });
  it("keeps zero readings and unknown values distinct", () => {
    const decoded = decodePlayers({
      status: "ready",
      players: [player(), player({ id: "unknown", battery: null, volume: null, charging: null })],
    });
    expect(decoded.players[0]?.battery).toBe(0);
    expect(decoded.players[0]?.volume).toBe(0);
    expect(decoded.players[1]?.battery).toBeNull();
    expect(decoded.players[1]?.charging).toBeNull();
  });

  it("keeps covers served as tiles", () => {
    const tile = "/api/v1/artwork/" + "c".repeat(64) + "/tile1";
    const decoded = decodePlayers({
      status: "ready",
      players: [player({ cover_url: tile, slot_cover_url: tile })],
    });
    expect(decoded.players[0]?.cover_url).toBe(tile);
    expect(decoded.players[0]?.slot_cover_url).toBe(tile);
  });

  it("rejects malformed telemetry, conflicting reports and duplicate IDs", () => {
    for (const changes of [
      { battery: -1 },
      { volume: 101 },
      { battery: 1.5 },
      { charging: 1 },
      { connection: "probably" },
      { playback: "0" },
      { card_presence: "maybe" },
      { id: "" },
      { observed_at: -1 },
      { observed_at: Infinity },
      { observed_at: 8640000000000001 },
      { sleep_timer_active: "yes" },
      { sleep_timer_seconds: -1 },
      { sleep_timer_seconds: 43201 },
      { sleep_timer_observed_at: -1 },
      { sleep_timer_seconds: 1 },
      { can_control_light: true },
    ]) {
      expect(() =>
        decodePlayers({ status: "ready", players: [{ ...player(), ...changes }] }),
      ).toThrow("invalid_response");
    }
    expect(() => decodePlayers({ status: "ready", players: [player(), player()] })).toThrow();
    expect(() => decodePlayers({ status: "unavailable", players: [player()] })).toThrow();
    expect(() => decodePlayers({ status: "ready", players: null })).toThrow();
  });

  it("never labels stale, remote or unknown cards as physically inserted", () => {
    expect(displayedCard(player())).toEqual({ kind: "physical", title: "Current" });
    expect(displayedCard(player({ card_presence: "remote" })).kind).toBe("remote");
    expect(displayedCard(player({ card_presence: "alarm" })).kind).toBe("alarm");
    expect(displayedCard(player({ card_presence: "alarm", card_title: "" }))).toEqual({
      kind: "alarm",
      title: "",
    });
    for (const changes of [
      { connection: "offline" },
      { connection: "unknown" },
      { card_presence: "unknown" },
      { card_presence: "none" },
      { card_title: "" },
    ]) {
      expect(displayedCard(player(changes))).toEqual({ kind: "last", title: "Previous" });
    }
    expect(displayedCard(player({ card_presence: "none", last_card: "" }))).toEqual({
      kind: "unknown",
      title: "",
    });
  });
});
