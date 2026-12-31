import { afterEach, describe, expect, it, vi } from "vitest";
import {
  decodePreferences,
  movePreference,
  putPlayerPreferences,
  PreferencesConflict,
} from "./player-preferences";

afterEach(() => vi.unstubAllGlobals());

describe("player preferences", () => {
  it("preserves hidden players in settings and validates the response boundary", () => {
    const valid = {
      revision: 2,
      players: [
        {
          id: "a",
          name: "Original",
          alias: "Local",
          hidden: true,
          history_paused: false,
          shell_colour: "purple",
        },
      ],
    };
    expect(decodePreferences(valid)).toEqual(valid);
    for (const value of [
      { revision: -1, players: [] },
      { revision: 1.5, players: [] },
      { revision: 1, players: [valid.players[0], valid.players[0]] },
      { revision: 1, players: [{ ...valid.players[0], hidden: 1 }] },
      { revision: 1, players: [{ ...valid.players[0], history_paused: "true" }] },
      { revision: 1, players: [{ ...valid.players[0], history_paused: undefined }] },
      { revision: 1, players: [{ ...valid.players[0], shell_colour: "url(evil)" }] },
      { revision: 1, players: [{ ...valid.players[0], shell_colour: 1 }] },
      { revision: 1, players: [{ ...valid.players[0], alias: "a".repeat(81) }] },
    ]) {
      expect(() => decodePreferences(value)).toThrow();
    }
  });

  it("reorders without mutating the original array and respects boundaries", () => {
    const rows = [
      {
        id: "a",
        name: "A",
        alias: "",
        hidden: false,
        history_paused: false,
        shell_colour: "white",
      },
      {
        id: "b",
        name: "B",
        alias: "",
        hidden: true,
        history_paused: false,
        shell_colour: "purple",
      },
    ];
    expect(movePreference(rows, 1, -1).map((row) => row.id)).toEqual(["b", "a"]);
    expect(rows.map((row) => row.id)).toEqual(["a", "b"]);
    expect(movePreference(rows, 0, -1)).toEqual(rows);
    expect(movePreference(rows, 1, 1)).toEqual(rows);
  });

  it("sends only local mutable fields, and reports revision conflicts", async () => {
    const value = {
      revision: 2,
      players: [
        {
          id: "a",
          name: "Original",
          alias: "Local",
          hidden: false,
          history_paused: false,
          shell_colour: "white",
        },
      ],
    };
    const fetcher = vi.fn().mockResolvedValue(new Response(JSON.stringify(value), { status: 200 }));
    vi.stubGlobal("fetch", fetcher);
    await putPlayerPreferences(value);
    expect(fetcher).toHaveBeenCalledWith(
      "/api/v1/players/preferences",
      expect.objectContaining({
        method: "PUT",
        credentials: "same-origin",
        headers: { "Content-Type": "application/json" },
        body: '{"revision":2,"players":[{"id":"a","alias":"Local","hidden":false,"shell_colour":"white","history_paused":false}]}',
      }),
    );
    fetcher.mockResolvedValue(new Response("{}", { status: 409 }));
    await expect(putPlayerPreferences(value)).rejects.toBeInstanceOf(PreferencesConflict);
  });
});
