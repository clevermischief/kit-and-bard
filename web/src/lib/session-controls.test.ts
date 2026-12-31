import { afterEach, describe, expect, it, vi } from "vitest";
import type { PlayerSession, PlayerView } from "./api/types.gen";
import {
  sendSessionControl,
  serviceTransport,
  sessionTakes,
  SessionControlError,
} from "./session-controls.svelte";

const session = (controls: string[]): PlayerSession => ({
  listener: "",
  part: 2,
  part_title: "Chapter 1",
  paused: false,
  rate: 1,
  observed_at: 1,
  part_position: 0,
  part_length: 0,
  item_position: null,
  item_length: 0,
  controls,
  rates: [],
});

const answer = (status: number, body: unknown) =>
  vi.fn(
    async () =>
      new Response(JSON.stringify(body), {
        status,
        headers: { "Content-Type": "application/json" },
      }),
  );

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("commands to a connected service's title", () => {
  it("draws only what the session lists", () => {
    expect(sessionTakes(session(["pause", "next"]), "next")).toBe(true);
    expect(sessionTakes(session(["pause", "next"]), "rate")).toBe(false);
    expect(sessionTakes(null, "next")).toBe(false);
    const player = (controls: string[], connection = "online") =>
      ({ connection, session: session(controls) }) as unknown as PlayerView;
    expect(serviceTransport(player(["play", "pause", "previous", "next"]))).toBe(true);
    expect(serviceTransport(player(["play", "pause", "rate"]))).toBe(false);
    expect(serviceTransport(player(["skip"], "offline"))).toBe(false);
  });

  it("sends one command to the player's session and reads the confirmed speed", async () => {
    const fetch = answer(200, { status: "done", rate: 1.25 });
    vi.stubGlobal("fetch", fetch);
    expect(await sendSessionControl("p 1", "rate", { rate: 1.25 })).toEqual({
      status: "done",
      rate: 1.25,
    });
    const [url, init] = fetch.mock.calls[0] as unknown as [string, RequestInit];
    expect(url).toBe("/api/v1/players/p%201/session/rate");
    expect(init.body).toBe(`{"rate":1.25}`);
  });

  it("says why a command was refused", async () => {
    for (const [status, error, failure] of [
      [409, "session_control_not_offered", "not_offered"],
      [422, "session_control_unsupported", "unsupported"],
      [409, "session_controls_not_allowed", "not_allowed"],
      [503, "session_control_unavailable", "unavailable"],
    ] as const) {
      vi.stubGlobal("fetch", answer(status, { error }));
      await expect(sendSessionControl("p1", "next", {})).rejects.toEqual(
        new SessionControlError(failure),
      );
    }
  });
});
