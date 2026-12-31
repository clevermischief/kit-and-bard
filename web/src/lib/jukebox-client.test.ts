import { describe, expect, it } from "vitest";
import type { HeraldPlayer } from "./api/types.gen";
import {
  decodeJukeboxState,
  decodePopular,
  EventParser,
  JukeboxClient,
  JukeboxRefusal,
  playerFacts,
  projectedPosition,
  withListener,
} from "./jukebox-client";
import { cardStartEnabled, controlEnabled } from "./player-controls";
import { displayedVolume, volumeLimitLabel } from "./player-presentation";

const KEY = "Qm9vay1zaGVsZi1yYWNjb29uLWx5cmUtdGFpbC1kZW0";

const player: HeraldPlayer = {
  id: "p1",
  name: "Maya's room",
  model: "v3",
  shell_colour: "sage",
  online: true,
  connection: "online",
  commandable: true,
  can_control: true,
  can_control_playback: true,
  can_start_card: true,
  card_presence: "remote",
  playback: "playing",
  card_id: "CardA",
  card_title: "Forest",
  cover: "/api/herald/v1/art/1-abc/def",
  chapter_key: "01",
  chapter_title: "One",
  track_key: "01",
  track_title: "One",
  position: 10,
  duration: 60,
  position_observed_at: 1_000_000,
  volume: 8,
  volume_max: 16,
  day_mode: true,
  day_night: null,
  battery: 80,
  charging: false,
};

function streamOf(...chunks: string[]): ReadableStream<Uint8Array> {
  const encoder = new TextEncoder();
  return new ReadableStream({
    start(controller) {
      for (const chunk of chunks) controller.enqueue(encoder.encode(chunk));
      controller.close();
    },
  });
}

describe("decodePopular", () => {
  it("reads both orders, and none for Last played from an older server", () => {
    expect(decodePopular({ cards: ["A", "B"], recent: ["B"] })).toEqual({
      popular: ["A", "B"],
      recent: ["B"],
    });
    expect(decodePopular({ cards: ["A"] })).toEqual({ popular: ["A"], recent: [] });
    expect(() => decodePopular({ cards: ["A"], recent: [7] })).toThrow();
  });
});

describe("EventParser", () => {
  it("joins events split across chunks and skips comments", () => {
    const seen: [string, string][] = [];
    const parser = new EventParser((kind, data) => seen.push([kind, data]));
    parser.push(": connected\n\nevent: play");
    parser.push('ers\ndata: {"a":1}\r\n\r\nevent: changed\ndata: {}\n');
    parser.push("\n: keepalive\n\n");
    expect(seen).toEqual([
      ["players", '{"a":1}'],
      ["changed", "{}"],
    ]);
  });
});

describe("decodeJukeboxState", () => {
  const state = {
    name: "Kitchen",
    controls: ["play"],
    open: true,
    closed: "",
    status: "ready",
    players: [player],
    cards: [{ id: "CardA", title: "Forest", cover: "" }],
    revision: 2,
  };

  it("accepts the server's state", () => {
    expect(decodeJukeboxState(state).players[0]?.name).toBe("Maya's room");
  });

  it("reads an older server's state, which had no people, look or control facts", () => {
    const older = Object.fromEntries(
      Object.entries(player).filter(
        ([key]) =>
          ![
            "connection",
            "commandable",
            "can_control_playback",
            "can_start_card",
            "card_presence",
            "day_mode",
            "day_night",
          ].includes(key),
      ),
    );
    const decoded = decodeJukeboxState({ ...state, players: [older] });
    expect(decoded.theme).toBe("system");
    expect(decoded.people).toEqual([]);
    expect(decoded.players[0]?.connection).toBe("online");
    expect(decoded.cards[0]?.people).toEqual([]);
  });

  it("refuses covers from anywhere but the jukebox's own art addresses", () => {
    expect(() =>
      decodeJukeboxState({
        ...state,
        cards: [{ id: "CardA", title: "Forest", cover: "https://example.com/x.png" }],
      }),
    ).toThrow();
    expect(() =>
      decodeJukeboxState({ ...state, players: [{ ...player, cover: "/api/v1/artwork/x/tile" }] }),
    ).toThrow();
  });
});

// The jukebox page enables each button by the player page's own rules.
describe("playerFacts", () => {
  it("lets an awake player with no card start one, while pause and skip wait for a card", () => {
    const idle = playerFacts({
      ...player,
      playback: "paused",
      card_id: "",
      chapter_key: "",
      track_key: "",
      card_presence: "unknown",
      can_control: false,
      can_control_playback: false,
    });
    expect(cardStartEnabled(idle)).toBe(true);
    expect(controlEnabled(idle, "resume")).toBe(false);
    expect(controlEnabled(idle, "chapter_next")).toBe(false);
    expect(controlEnabled(idle, "volume_down")).toBe(true);
  });

  it("refuses everything on a player without a command guard", () => {
    const asleep = playerFacts({ ...player, commandable: false });
    expect(cardStartEnabled(asleep)).toBe(false);
    expect(controlEnabled(asleep, "pause")).toBe(false);
    expect(controlEnabled(asleep, "volume_up")).toBe(false);
  });

  it("shows the volume step and the limit in force, as the player page does", () => {
    for (let step = 0; step <= 16; step++)
      expect(displayedVolume(playerFacts({ ...player, volume: step }))).toBe(step);
    const night = playerFacts({ ...player, volume: 9, volume_max: 9, day_mode: false });
    expect(volumeLimitLabel(night)).not.toBe("");
    expect(controlEnabled(night, "volume_up")).toBe(false);
    const saved = playerFacts({
      ...player,
      volume_max: null,
      day_mode: false,
      day_night: { day_max: 16, night_max: 6, day_starts: "07:00", night_starts: "19:00" },
    });
    expect(volumeLimitLabel(saved)).not.toBe("");
  });
});

describe("JukeboxClient", () => {
  it("sends the key as a Bearer header and no cookies", async () => {
    let seen: RequestInit | undefined;
    const client = new JukeboxClient(KEY, (_input, init) => {
      seen = init;
      return Promise.resolve(new Response("{}", { status: 202 }));
    });
    await client.command("p1", { action: "pause" });
    expect(new Headers(seen?.headers).get("Authorization")).toBe(`Bearer ${KEY}`);
    expect(seen?.credentials).toBe("omit");
  });

  it("keeps the server's refusal code", async () => {
    const client = new JukeboxClient(KEY, () =>
      Promise.resolve(new Response(JSON.stringify({ error: "key_paused" }), { status: 409 })),
    );
    await expect(client.command("p1", { action: "stop" })).rejects.toEqual(
      new JukeboxRefusal("key_paused", 409),
    );
  });

  it("ends the stream as revoked on a revoked event or a 401", async () => {
    const players: string[] = [];
    let changed = 0;
    const body = streamOf(
      'event: players\ndata: {"open":true,"closed":"","status":"ready","players":[]}\n\n',
      "event: changed\ndata: {}\n\n",
      "event: revoked\ndata: {}\n\n",
    );
    const live = new JukeboxClient(KEY, () => Promise.resolve(new Response(body, { status: 200 })));
    const on = {
      players: () => {
        players.push("players");
      },
      changed: () => {
        changed++;
      },
    };
    await expect(live.events(new AbortController().signal, on)).resolves.toBe("revoked");
    expect(players).toEqual(["players"]);
    expect(changed).toBe(1);
    const gone = new JukeboxClient(KEY, () => Promise.resolve(new Response("{}", { status: 401 })));
    await expect(gone.events(new AbortController().signal, on)).resolves.toBe("revoked");
    const down = new JukeboxClient(KEY, () => Promise.reject(new Error("offline")));
    await expect(down.events(new AbortController().signal, on)).resolves.toBe("ended");
  });
});

describe("projectedPosition", () => {
  it("moves on while playing and stops at the end", () => {
    expect(projectedPosition(player, 1_005_000)).toBe(15);
    expect(projectedPosition(player, 2_000_000)).toBe(60);
    expect(projectedPosition({ ...player, playback: "paused" }, 1_005_000)).toBe(10);
    expect(projectedPosition({ ...player, position: null }, 1_005_000)).toBeNull();
  });
});

describe("withListener", () => {
  it("names the chosen child on plays only", () => {
    expect(withListener({ action: "play", card_id: "CardA" }, 3)).toEqual({
      action: "play",
      card_id: "CardA",
      person_id: 3,
    });
    expect(withListener({ action: "play", card_id: "CardA", chapter_key: "02" }, 3)).toEqual({
      action: "play",
      card_id: "CardA",
      chapter_key: "02",
      person_id: 3,
    });
    expect(withListener({ action: "play", card_id: "CardA" }, null)).toEqual({
      action: "play",
      card_id: "CardA",
    });
    expect(withListener({ action: "pause" }, 3)).toEqual({ action: "pause" });
  });
});
