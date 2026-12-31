import { afterEach, describe, expect, it, vi } from "vitest";
import {
  applyDeleteData,
  applyForgetPlayer,
  disconnectAccount,
  formatOldestDate,
  formatStorageBytes,
  getDataSummary,
  previewDeleteData,
  previewForgetPlayer,
  resetHouseholdData,
  resetPhraseMatches,
} from "./data-privacy";

function mockJSON(body: unknown) {
  return vi.spyOn(globalThis, "fetch").mockResolvedValue(
    new Response(JSON.stringify(body), {
      status: 200,
      headers: { "Content-Type": "application/json" },
    }),
  );
}

describe("data privacy helpers", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("checks the reset confirmation phrase strictly", () => {
    const phrase = "I understand. Reset my data";
    expect(resetPhraseMatches(phrase, phrase)).toBe(true);
    expect(resetPhraseMatches("i understand. reset my data", phrase)).toBe(false);
    expect(resetPhraseMatches(` ${phrase} `, phrase)).toBe(false);
    expect(resetPhraseMatches("", phrase)).toBe(false);
    expect(resetPhraseMatches("", "")).toBe(false);
  });

  it("formats storage sizes cleanly", () => {
    expect(formatStorageBytes(0)).toBe("0 B");
    expect(formatStorageBytes(512)).toBe("512 B");
    expect(formatStorageBytes(2048)).toBe("2.0 KB");
    expect(formatStorageBytes(15 * 1024 * 1024)).toBe("15 MB");
  });

  it("formats oldest timestamps or empty when unset", () => {
    expect(formatOldestDate(0)).toBe("");
    expect(formatOldestDate(Date.UTC(2026, 5, 15), "en-US")).toContain("2026");
  });

  it("narrows GET /api/v1/data/summary", async () => {
    mockJSON({
      modules: ["players", "studio"],
      history_retention_days: 365,
      battery_retention_days: 90,
      battery_enabled: true,
      studio_media_enabled: true,
      items: [
        { kind: "history", count: 12, oldest_at: 1700000000000, bytes: 0, retention_days: 365 },
      ],
      players: [
        {
          id: "p1",
          name: "Bedroom",
          model: "v3",
          history_count: 12,
          battery_count: 4,
          bookmark_count: 2,
          snapshot_count: 3,
        },
      ],
    });
    const summary = await getDataSummary();
    expect(summary.modules).toEqual(["players", "studio"]);
    expect(summary.items[0]?.count).toBe(12);
    expect(summary.players[0]?.snapshot_count).toBe(3);
  });

  it("narrows delete, forget, disconnect, and reset endpoints", async () => {
    mockJSON({
      kind: "history",
      player_id: "p1",
      player_name: "Bedroom",
      count: 4,
      oldest_at: 1000,
      bytes: 0,
      token: "tok-1",
    });
    expect((await previewDeleteData("history", "p1")).token).toBe("tok-1");

    vi.restoreAllMocks();
    mockJSON({ ok: true, kind: "history", player_id: "p1", deleted: 4, bytes: 0 });
    expect((await applyDeleteData("tok-1")).deleted).toBe(4);

    vi.restoreAllMocks();
    mockJSON({
      player_id: "p1",
      name: "Bedroom",
      model: "v3",
      history_count: 1,
      battery_count: 2,
      bookmark_count: 1,
      snapshot_count: 3,
      listener_links: 1,
      routine_links: 0,
      api_key_links: 1,
      token: "tok-2",
    });
    expect((await previewForgetPlayer("p1")).snapshot_count).toBe(3);

    vi.restoreAllMocks();
    mockJSON({ ok: true, player_id: "p1", name: "Bedroom", removed_snapshots: 3 });
    expect((await applyForgetPlayer("tok-2")).removed_snapshots).toBe(3);

    vi.restoreAllMocks();
    mockJSON({ ok: true, app: "players", upstream_revoked: false });
    expect((await disconnectAccount("players")).upstream_revoked).toBe(false);

    vi.restoreAllMocks();
    mockJSON({ ok: true, restarting: true });
    expect((await resetHouseholdData("I understand. Reset my data")).restarting).toBe(true);
  });
});
