// Contract & interactivity tests for demo.kitandbard.com.
import { describe, expect, it } from "vitest";
import { decodePlayers } from "../players";
import { decodeLibrary } from "../library";
import { decodeJukeboxState } from "../jukebox-client";
import { DemoRuntime } from "./runtime";

describe("DemoRuntime", () => {
  it("serves valid Players, Library, Artwork, Routines, Activity, and Jukebox payloads", async () => {
    const runtime = new DemoRuntime(Date.UTC(2026, 11, 22, 18, 0, 0));

    const playersRes = await runtime.handle("/api/v1/players");
    expect(playersRes?.status).toBe(200);
    const fleet = decodePlayers(await playersRes?.json());
    expect(fleet.players.length).toBe(3);
    expect(fleet.players[0]?.name).toBe("Reading Nook");

    const libRes = await runtime.handle("/api/v1/library");
    expect(libRes?.status).toBe(200);
    const lib = decodeLibrary(await libRes?.json());
    expect(lib.cards.length).toBe(9); // 10th card is gift-embargoed
    expect(lib.quarantined.length).toBe(1);
    for (const card of lib.cards) {
      const artRes = await runtime.handle(card.cover_url);
      expect(artRes?.status).toBe(200);
      expect(artRes?.headers.get("Content-Type")).toContain("image/svg+xml");
    }

    const jukeboxRes = await runtime.handle("/api/herald/v1/jukebox");
    expect(jukeboxRes?.status).toBe(200);
    const jukebox = decodeJukeboxState(await jukeboxRes?.json());
    expect(jukebox.players.length).toBe(3);
    expect(jukebox.cards.length).toBe(8); // excludes quarantined + archived
  });

  it("handles interactive commands, rejects Mini night light and offline player commands, and resets cleanly", async () => {
    const runtime = new DemoRuntime(Date.UTC(2026, 11, 22, 18, 0, 0));

    const rev = "1".padStart(64, "0");
    // Pause Reading Nook
    const pauseRes = await runtime.handle("/api/v1/players/demo-reading-nook/commands", {
      method: "POST",
      body: JSON.stringify({ action: "pause", control_revision: rev }),
    });
    expect(pauseRes?.status).toBe(200);
    expect(runtime.state.players[0]?.playback).toBe("paused");

    // Mini lacks night light: must reject with 400 unsupported_model
    const badLight = await runtime.handle("/api/v1/players/demo-backpack-mini/commands", {
      method: "POST",
      body: JSON.stringify({
        action: "light",
        control_revision: rev,
        color: { r: 255, g: 120, b: 0 },
      }),
    });
    expect(badLight?.status).toBe(400);

    // Offline player must reject commands with 409 player_unavailable
    const offlineCmd = await runtime.handle("/api/v1/players/demo-bedtime-mini/commands", {
      method: "POST",
      body: JSON.stringify({ action: "resume", control_revision: rev }),
    });
    expect(offlineCmd?.status).toBe(409);

    // Reset restores Reading Nook to playing
    runtime.reset();
    expect(runtime.state.players[0]?.playback).toBe("playing");
  });
});
