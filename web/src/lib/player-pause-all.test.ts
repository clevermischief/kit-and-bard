import { afterEach, describe, expect, it, vi } from "vitest";
import type { PlayerView } from "./api/types.gen";
import { samplePlayers } from "./player-fixtures";
import {
  beginPause,
  finishPauses,
  observePauses,
  pauseEligible,
  pauseReceipts,
  pauseRequest,
  sendPauseAll,
} from "./player-pause-all";

afterEach(() => vi.unstubAllGlobals());

function player(changes: Partial<PlayerView> = {}): PlayerView {
  const sample = samplePlayers()[0];
  if (!sample) throw new Error("missing fixture");
  return {
    ...sample,
    id: "invented",
    control_revision: "a".repeat(64),
    can_control_playback: true,
    ...changes,
  };
}

describe("pause all", () => {
  it("captures the click-time fleet and excludes unsafe playback", () => {
    const playing = player();
    const players = [
      playing,
      player({ id: "offline", connection: "offline" }),
      player({ id: "alarm", card_presence: "alarm" }),
      player({ id: "paused", playback: "paused" }),
    ];
    expect(players.map(pauseEligible)).toEqual([true, false, false, false]);
    const request = pauseRequest(players);
    playing.control_revision = "b".repeat(64);
    expect(request.players[0]?.control_revision).toBe("a".repeat(64));
    expect(beginPause(players).map((row) => row.status)).toEqual([
      "sending",
      "skipped",
      "skipped",
      "skipped",
    ]);
  });

  it("treats handoff, ACKs and metadata as pending; only new paused reports confirm", () => {
    const rows = beginPause([player()]);
    const waiting = pauseReceipts(rows, { players: [{ id: "invented", status: "sent" }] });
    expect(waiting[0]?.status).toBe("waiting");
    expect(observePauses(waiting, [player({ card_title: "Metadata" })])).toBe(waiting);
    expect(observePauses(waiting, [player({ playback: "paused" })])).toBe(waiting);
    expect(
      observePauses(waiting, [
        player({ playback: "paused", connection: "offline", control_revision: "b".repeat(64) }),
      ]),
    ).toBe(waiting);
    const confirmed = observePauses(waiting, [
      player({ playback: "paused", control_revision: "b".repeat(64) }),
    ]);
    expect(confirmed[0]?.status).toBe("paused");
    expect(
      pauseReceipts(confirmed, { players: [{ id: "invented", status: "sent" }] })[0]?.status,
    ).toBe("paused");
    expect(finishPauses(waiting)[0]?.status).toBe("unconfirmed");
  });

  it("keeps partial failures separate and never adds newly discovered players", () => {
    const players = [player(), player({ id: "second" })];
    const rows = pauseReceipts(beginPause(players), {
      players: [
        { id: "invented", status: "changed" },
        { id: "second", status: "unconfirmed" },
      ],
    });
    expect(rows.map((row) => row.status)).toEqual(["changed", "unconfirmed"]);
    expect(observePauses(rows, [player({ id: "new" })])).toHaveLength(2);
  });

  it("posts one exact bounded request and rejects duplicate, foreign or malformed results", async () => {
    const input = pauseRequest([player()]);
    const fetcher = vi
      .fn()
      .mockResolvedValue(new Response('{"players":[{"id":"invented","status":"sent"}]}'));
    vi.stubGlobal("fetch", fetcher);
    const signal = new AbortController().signal;
    await expect(sendPauseAll(input, signal)).resolves.toEqual({
      players: [{ id: "invented", status: "sent" }],
    });
    expect(fetcher).toHaveBeenCalledWith(
      "/api/v1/players/pause-all",
      expect.objectContaining({ method: "POST", signal, body: JSON.stringify(input) }),
    );
    fetcher.mockResolvedValue(new Response("{}", { status: 503 }));
    await expect(sendPauseAll(input, signal)).rejects.toThrow();
    expect(fetcher).toHaveBeenCalledTimes(2);
    for (const players of [
      [],
      [{ id: "foreign", status: "sent" }],
      [{ id: "invented", status: "paused" }],
      [
        { id: "invented", status: "sent" },
        { id: "invented", status: "sent" },
      ],
    ]) {
      fetcher.mockResolvedValue(new Response(JSON.stringify({ players })));
      await expect(sendPauseAll(input, signal)).rejects.toThrow();
    }
  });
});
