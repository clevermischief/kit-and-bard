import { describe, expect, it } from "vitest";
import { decodeEntry, decodePage } from "./command-log";
import { fromLocalInput, toLocalInput } from "./components/key-time";
import {
  clock,
  decodeKey,
  decodeKeyLink,
  decodeKeyList,
  isJukebox,
  jukeboxPage,
  minutes,
  newKey,
  parseOrigins,
  PERMISSIONS,
} from "./api-keys";

const row = {
  id: 1,
  name: "Kitchen",
  all_players: true,
  players: [],
  all_cards: false,
  cards: ["CardA"],
  preset: "jukebox",
  permissions: ["cards.read", "page.jukebox", "play", "players.read"],
  schedule: [{ days: 31, from: 420, to: 1140 }],
  paused: false,
  origins: [],
  expires_at: 0,
  created_at: 1,
  last_used_at: 0,
  last_used_ip: "",
  revision: 1,
  secret: "",
};
const presets = [
  {
    id: "jukebox",
    permissions: [
      "players.read",
      "cards.read",
      "people.read",
      "page.jukebox",
      "play",
      "chapter",
      "restart",
      "pause",
      "stop",
      "skip",
      "volume",
    ],
  },
  {
    id: "speaker_bridge",
    permissions: ["players.read", "cards.read", "play", "pause", "stop", "volume"],
  },
  { id: "custom", permissions: [] },
];

describe("API keys", () => {
  it("starts a new key from its preset with every player and the whole library", () => {
    const fresh = newKey("jukebox", presets);
    expect(fresh.all_players && fresh.all_cards).toBe(true);
    expect(fresh.permissions).toContain("page.jukebox");
    expect(fresh.schedule).toEqual([]);
    expect(fresh.expires_at).toBe(0);
    expect(newKey("custom", presets).permissions).toEqual([]);
  });
  it("decodes a key and rejects malformed ones", () => {
    expect(decodeKey(row).cards).toEqual(["CardA"]);
    expect(isJukebox(decodeKey(row))).toBe(true);
    expect(isJukebox(decodeKey({ ...row, permissions: ["players.read"] }))).toBe(false);
    expect(() => decodeKey({ ...row, paused: "no" })).toThrow();
    expect(() => decodeKey({ ...row, preset: "admin" })).toThrow();
    expect(() => decodeKey({ ...row, schedule: [{ days: 0, from: 0, to: 60 }] })).toThrow();
  });
  it("keeps a key's secret, with or without the kb_ prefix, or none for an old jukebox", () => {
    const old = "b".repeat(43),
      fresh = "kb_" + "c".repeat(43);
    expect(decodeKey({ ...row, secret: old }).secret).toBe(old);
    expect(decodeKey({ ...row, secret: fresh }).secret).toBe(fresh);
    expect(decodeKey(row).secret).toBe("");
    expect(() => decodeKey({ ...row, secret: "../api" })).toThrow();
    expect(jukeboxPage(fresh)).toBe("/jukebox/" + fresh);
  });
  it("accepts only well-formed secrets in a link, and a page only for a jukebox", () => {
    const secret = "kb_" + "a".repeat(43);
    expect(decodeKeyLink({ key: row, secret, page: "/jukebox/" + secret }).secret).toBe(secret);
    expect(
      decodeKeyLink({ key: { ...row, permissions: ["players.read"] }, secret, page: "" }).page,
    ).toBe("");
    expect(() => decodeKeyLink({ key: row, secret: "short", page: "/jukebox/x" })).toThrow();
  });
  it("decodes the list with its presets and permissions", () => {
    const list = decodeKeyList({
      keys: [row],
      permissions: [...PERMISSIONS],
      presets,
      max_keys: 20,
      max_players: 16,
      max_cards: 500,
      max_origins: 8,
      max_windows: 14,
      max_name_length: 40,
      max_people: 16,
    });
    expect(list.keys).toHaveLength(1);
    expect(list.presets.map((p) => p.id)).toEqual(["jukebox", "speaker_bridge", "custom"]);
  });
  it("parses browser origins one per line", () => {
    expect(parseOrigins("http://Dash.lan:8123/\n  https://wall.local ")).toEqual([
      "http://dash.lan:8123",
      "https://wall.local",
    ]);
    expect(parseOrigins("")).toEqual([]);
    expect(parseOrigins("http://dash.lan/path")).toBeNull();
    expect(parseOrigins("ftp://dash.lan")).toBeNull();
  });
  it("converts opening times and expiry fields", () => {
    expect(clock(450)).toBe("07:30");
    expect(minutes("19:05")).toBe(1145);
    expect(minutes("7:05")).toBeNull();
    expect(minutes("12:75")).toBeNull();
    expect(fromLocalInput("")).toBe(0);
    expect(fromLocalInput("tonight")).toBeNull();
    const at = fromLocalInput("2026-11-25T21:30");
    expect(at).toBeGreaterThan(0);
    expect(toLocalInput(at ?? 0)).toBe("2026-11-25T21:30");
    expect(toLocalInput(0)).toBe("");
  });
});

describe("command log", () => {
  const entry = {
    id: 3,
    at: 1800000000000,
    player_id: "p1",
    player_name: "Bedroom",
    action: "card_start",
    detail: { card_id: "CardA", level: 4 },
    source: {
      kind: "key",
      id: 2,
      name: "Speaker bridge",
      via: "herald",
      client_ip: "192.168.1.20",
    },
    result: "sent",
  };
  it("decodes entries with their source and detail", () => {
    const decoded = decodeEntry(entry);
    expect(decoded.source.client_ip).toBe("192.168.1.20");
    expect(decoded.detail.card_id).toBe("CardA");
    expect(decoded.detail.level).toBe(4);
    expect(() => decodeEntry({ ...entry, source: { ...entry.source, kind: "child" } })).toThrow();
  });
  it("decodes a page and its cursor", () => {
    expect(decodePage({ entries: [entry], before: 0 }).entries).toHaveLength(1);
    expect(() => decodePage({ entries: "x", before: 0 })).toThrow();
  });
});
