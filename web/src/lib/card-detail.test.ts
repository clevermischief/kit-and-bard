import { describe, expect, it } from "vitest";
import {
  cardPlayObserved,
  cardRuntime,
  decodeCardDetail,
  defaultCardPlayer,
  loadLastCardPlayer,
  saveLastCardPlayer,
} from "./card-detail";
import { samplePlayers } from "./player-fixtures";

function detail() {
  return {
    card: {
      id: "CardA",
      title: "Forest",
      cover_url: "",
      author: "",
      series: "",
      kind: "official",
      description: "A story",
      added_at: null,
      changed_at: null,
      played_at: null,
      duration: null,
    },
    revision: "a".repeat(64),
    contents_available: true,
    metadata: [{ key: "abridged", value: "false" }],
    chapters: [
      {
        key: "chapter",
        title: "First",
        duration: 90,
        icon_url: "https://media-secure-v2.api.yotoplay.com/icons/abcdefgh",
        tracks: [{ key: "track", title: "First track", duration: 90, icon_url: "" }],
      },
    ],
  };
}

describe("card inspector", () => {
  it("preserves chapter and track keys and refuses injected assets or malformed counts", () => {
    expect(decodeCardDetail(detail()).chapters[0]?.tracks[0]?.key).toBe("track");
    for (const value of [
      { ...detail(), revision: "old" },
      { ...detail(), contents_available: "yes" },
      { ...detail(), chapters: [{ ...detail().chapters[0], icon_url: "https://evil.test/icon" }] },
      { ...detail(), chapters: [{ ...detail().chapters[0], duration: -1 }] },
      { ...detail(), metadata: [{ key: "field", value: 12 }] },
    ])
      expect(() => decodeCardDetail(value)).toThrow();
  });
  it("formats exact runtimes and retains unknown or zero values", () => {
    expect(cardRuntime(null)).toBe("Unknown");
    expect(cardRuntime(0)).toBe("00:00");
    expect(cardRuntime(90)).toBe("01:30");
    expect(cardRuntime(3661)).toBe("1:01:01");
  });
  it("requires a fresh playing report of the exact requested selection", () => {
    const base = samplePlayers()[0];
    if (!base) throw new Error("missing fixture");
    const target = { revision: "a", card: "CardA", chapter: "chapter", track: "track" };
    const player = {
      ...base,
      can_start_card: true,
      control_revision: "b",
      active_card_id: "CardA",
      active_chapter_key: "chapter",
      active_track_key: "track",
    };
    expect(cardPlayObserved(player, target)).toBe(true);
    for (const patch of [
      { playback: "paused" },
      { connection: "offline" },
      { control_revision: "a" },
      { active_card_id: "CardB" },
      { active_chapter_key: "wrong" },
      { active_track_key: "other" },
      { can_start_card: false },
    ]) {
      expect(cardPlayObserved({ ...player, ...patch }, target)).toBe(false);
    }
    expect(cardPlayObserved(player, { ...target, chapter: "", track: "" })).toBe(true);
  });
});

describe("default card player", () => {
  it("prefers the remembered player while it is online", () => {
    const players = samplePlayers();
    const online = players.filter((player) => player.connection === "online");
    const last = online.at(-1);
    if (!last) throw new Error("missing sample");
    expect(defaultCardPlayer(players, last.id)).toBe(last.id);
    const offline = players.find((player) => player.connection !== "online");
    if (offline) expect(defaultCardPlayer(players, offline.id)).toBe(defaultCardPlayer(players));
  });

  it("survives storage that throws", () => {
    const broken = {
      getItem: () => {
        throw new Error("blocked");
      },
      setItem: () => {
        throw new Error("blocked");
      },
    };
    expect(loadLastCardPlayer(broken)).toBe("");
    expect(() => saveLastCardPlayer(broken, "x")).not.toThrow();
    expect(loadLastCardPlayer(undefined)).toBe("");
  });
});
