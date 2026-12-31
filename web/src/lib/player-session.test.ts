import { describe, expect, it } from "vitest";
import type { PlayerSession } from "./api/types.gen";
import { decodePlayers } from "./players";
import { decodeSession, sessionClock, sessionRate } from "./player-session";

const AT = 1800000000000;
const session = (change: Partial<PlayerSession> = {}): PlayerSession => ({
  listener: "Sam",
  part: 2,
  part_title: "Chapter 1",
  paused: false,
  rate: 1,
  observed_at: AT,
  part_position: 4400,
  part_length: 1057700,
  item_position: 16000,
  item_length: 24749000,
  controls: [],
  rates: [],
  ...change,
});

describe("what a connected service is playing on a stream", () => {
  it("counts each clock on from the service's reading, at its speed", () => {
    expect(sessionClock(session(), "part", AT)).toEqual({ position: 4, length: 1057 });
    expect(sessionClock(session(), "part", AT + 10_000)).toEqual({ position: 14, length: 1057 });
    expect(sessionClock(session(), "item", AT + 60_000)).toEqual({ position: 76, length: 24749 });
    expect(sessionClock(session({ rate: 1.5 }), "part", AT + 10_000)?.position).toBe(19);
    // A paused session stands still, however long ago it was read.
    expect(sessionClock(session({ paused: true }), "part", AT + 600_000)?.position).toBe(4);
    // A page whose clock is behind the server's never counts back before the reading.
    expect(sessionClock(session(), "part", AT - 30_000)?.position).toBe(4);
  });

  it("never runs past the end, and shows a place without a length", () => {
    expect(sessionClock(session(), "part", AT + 86_400_000)).toEqual({
      position: 1057,
      length: 1057,
    });
    expect(sessionClock(session({ item_length: 0 }), "item", AT + 5_000)).toEqual({
      position: 21,
      length: 0,
    });
    expect(sessionClock(session({ part_position: null }), "part", AT)).toBeNull();
  });

  it("writes the speed as a parent reads it", () => {
    expect(sessionRate(session({ rate: 1.25 }))).toBe("1.25");
    expect(sessionRate(session({ rate: 1.2500000001 }))).toBe("1.25");
    expect(sessionRate(session({ rate: 2 }))).toBe("2");
  });

  it("reads a session whole or refuses it", () => {
    expect(decodeSession(null)).toBeNull();
    expect(decodeSession(undefined)).toBeNull();
    expect(decodeSession({ ...session(), extra: "ignored" })).toEqual(session());
    expect(
      decodeSession(
        session({
          part_position: null,
          item_position: null,
          part: 0,
          part_title: "",
          listener: "",
        }),
      )?.part_position,
    ).toBeNull();
    for (const bad of [
      { rate: 0 },
      { rate: 99 },
      { rate: Number.NaN },
      { part_position: -1 },
      { part_length: 1.5 },
      { observed_at: -5 },
      { part: 2001 },
      { listener: "x".repeat(201) },
    ]) {
      expect(() => decodeSession({ ...session(), ...bad }), JSON.stringify(bad)).toThrow(
        "invalid_response",
      );
    }
    expect(() => decodeSession({ ...session(), paused: "no" })).toThrow("invalid_response");
    expect(() => decodeSession([session()])).toThrow("invalid_response");
  });

  it("keeps the commands it knows and the speeds to offer", () => {
    const read = (change: Record<string, unknown>) => decodeSession({ ...session(), ...change });
    expect(read({ controls: ["pause", "jump", "rate"], rates: [1, 1.5] })).toEqual(
      session({ controls: ["pause", "rate"], rates: [1, 1.5] }),
    );
    const older: Record<string, unknown> = { ...session() };
    delete older["controls"];
    delete older["rates"];
    expect(decodeSession(older)).toEqual(session());
    for (const bad of [{ controls: "pause" }, { rates: [0] }, { rates: [9] }, { rates: ["1"] }]) {
      expect(() => read(bad), JSON.stringify(bad)).toThrow("invalid_response");
    }
  });
});

describe("a player's session in the player list", () => {
  const player = (change: Record<string, unknown>) => ({
    id: "p1",
    name: "Den",
    model: "v3",
    shell_colour: "",
    connection: "online",
    playback: "playing",
    card_presence: "physical",
    card_title: "The Lantern Boat",
    last_card: "",
    track_title: "",
    chapter_title: "",
    chapter_number: 1,
    chapter_label: "1",
    cover_url: "",
    icon_url: "",
    slot_card_title: "",
    slot_cover_url: "",
    card_inserted: true,
    position: null,
    duration: null,
    battery: 50,
    charging: false,
    volume: 25,
    observed_at: AT,
    active_card_id: "",
    active_chapter_key: "",
    active_track_key: "",
    can_start_card: false,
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
    stream: true,
    streaming_since: AT,
    session: session(),
    ...change,
  });
  const read = (change: Record<string, unknown> = {}) =>
    decodePlayers({ status: "ready", players: [player(change)] }).players[0]?.session;

  it("is kept only while the player itself is online and on a stream", () => {
    expect(read()).toEqual(session());
    expect(read({ session: null })).toBeNull();
    expect(read({ stream: false, streaming_since: 0 })).toBeNull();
    expect(read({ connection: "offline", card_inserted: false })).toBeNull();
  });
});
