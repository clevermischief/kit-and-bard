// API keys: what another home service or a jukebox uses to reach the players
// without the Yoto sign-in. Settings edits them here and shows each key again.
import { dashboardJSON, record } from "./api";
import type { Key, KeyInput, KeyLink, KeyList, KeyPreset, Opening } from "./api/types.gen";
import { THEMES } from "./theme";

export const HERALD_API = "/api/herald/v1";
export const PLAYER_CONTROLS = [
  "play",
  "chapter",
  "restart",
  "pause",
  "stop",
  "skip",
  "volume",
] as const;
export type PlayerControl = (typeof PLAYER_CONTROLS)[number];

/** Permissions in the groups Settings shows them in. */
export const PERMISSION_GROUPS = {
  read: ["players.read", "cards.read", "people.read", "battery.read", "routines.read"],
  play: [...PLAYER_CONTROLS, "pause_all"],
  extras: ["sleep_timer", "night_light", "routines.run"],
  pages: ["page.jukebox"],
} as const;
export type Permission = (typeof PERMISSION_GROUPS)[keyof typeof PERMISSION_GROUPS][number];
export const PERMISSIONS: readonly Permission[] = Object.values(PERMISSION_GROUPS).flat();

export const PRESETS = ["jukebox", "speaker_bridge", "automation", "read_only", "custom"] as const;
export type Preset = (typeof PRESETS)[number];

/** Whether a key opens the jukebox page and is named a jukebox in the command log. */
export function isJukebox(key: Key): boolean {
  return key.permissions.includes("page.jukebox");
}

export const JUKEBOX_PEOPLE = ["all", "chosen", "none"] as const;
export type JukeboxPeople = (typeof JUKEBOX_PEOPLE)[number];

export class KeyError extends Error {}

// New keys start with kb_; keys made before that have no prefix.
const SECRET = /^(kb_)?[A-Za-z0-9_-]{43}$/;

/** The jukebox page's path for a key. */
export function jukeboxPage(secret: string): string {
  return "/jukebox/" + secret;
}

function integer(value: unknown, min: number, max: number): number {
  if (typeof value !== "number" || !Number.isSafeInteger(value) || value < min || value > max)
    throw new Error("invalid_response");
  return value;
}

function text(value: unknown, max: number): string {
  if (typeof value !== "string" || [...value].length > max) throw new Error("invalid_response");
  return value;
}

function texts(value: unknown, limit: number, max: number): string[] {
  if (!Array.isArray(value) || value.length > limit) throw new Error("invalid_response");
  return value.map((item) => text(item, max));
}

function oneOf(value: unknown, allowed: readonly string[], fallback: string): string {
  if (value === undefined) return fallback;
  if (typeof value !== "string" || !allowed.includes(value)) throw new Error("invalid_response");
  return value;
}

function personIDs(value: unknown): number[] {
  if (value === undefined) return [];
  if (!Array.isArray(value) || value.length > 64) throw new Error("invalid_response");
  return value.map((item) => integer(item, 1, Number.MAX_SAFE_INTEGER));
}

function opening(value: unknown): Opening {
  const row = record(value);
  return {
    days: integer(row["days"], 1, 127),
    from: integer(row["from"], 0, 1439),
    to: integer(row["to"], 0, 1440),
  };
}

export function decodeKey(value: unknown): Key {
  const row = record(value),
    schedule = row["schedule"];
  if (
    typeof row["all_players"] !== "boolean" ||
    typeof row["all_cards"] !== "boolean" ||
    typeof row["paused"] !== "boolean" ||
    !Array.isArray(schedule) ||
    schedule.length > 14
  ) {
    throw new Error("invalid_response");
  }
  return {
    id: integer(row["id"], 1, Number.MAX_SAFE_INTEGER),
    name: text(row["name"], 40),
    all_players: row["all_players"],
    players: texts(row["players"], 16, 128),
    all_cards: row["all_cards"],
    cards: texts(row["cards"], 500, 32),
    preset: oneOf(row["preset"], PRESETS, "custom"),
    permissions: texts(row["permissions"], PERMISSIONS.length, 32),
    schedule: schedule.map(opening),
    paused: row["paused"],
    origins: texts(row["origins"], 8, 256),
    people: oneOf(row["people"] === "linked" ? "all" : row["people"], JUKEBOX_PEOPLE, "all"),
    people_ids: personIDs(row["people_ids"]),
    theme: oneOf(row["theme"], THEMES, "system"),
    expires_at: integer(row["expires_at"] ?? 0, 0, Number.MAX_SAFE_INTEGER),
    created_at: integer(row["created_at"], 0, Number.MAX_SAFE_INTEGER),
    last_used_at: integer(row["last_used_at"], 0, Number.MAX_SAFE_INTEGER),
    last_used_ip: text(row["last_used_ip"] ?? "", 45),
    revision: integer(row["revision"], 1, Number.MAX_SAFE_INTEGER),
    secret: secretOf(row["secret"]),
  };
}

// A key made as a jukebox before secrets were kept has an empty secret.
function secretOf(value: unknown): string {
  const secret = text(value, 64);
  if (secret !== "" && !SECRET.test(secret)) throw new Error("invalid_response");
  return secret;
}

function decodePreset(value: unknown): KeyPreset {
  const row = record(value);
  return {
    id: oneOf(row["id"], PRESETS, "custom"),
    permissions: texts(row["permissions"], PERMISSIONS.length, 32),
  };
}

export function decodeKeyList(value: unknown): KeyList {
  const row = record(value),
    list = row["keys"],
    presets = row["presets"];
  if (!Array.isArray(list) || list.length > 100 || !Array.isArray(presets) || presets.length > 16)
    throw new Error("invalid_response");
  return {
    keys: list.map(decodeKey),
    permissions: texts(row["permissions"], 32, 32),
    presets: presets.map(decodePreset),
    max_keys: integer(row["max_keys"], 1, 1000),
    max_players: integer(row["max_players"], 1, 1000),
    max_cards: integer(row["max_cards"], 1, 100000),
    max_origins: integer(row["max_origins"], 0, 100),
    max_windows: integer(row["max_windows"], 0, 100),
    max_name_length: integer(row["max_name_length"], 1, 200),
    max_people: row["max_people"] === undefined ? 16 : integer(row["max_people"], 0, 1000),
  };
}

export function decodeKeyLink(value: unknown): KeyLink {
  const row = record(value),
    secret = text(row["secret"], 64);
  if (!SECRET.test(secret)) throw new Error("invalid_response");
  return { key: decodeKey(row["key"]), secret, page: text(row["page"], 128) };
}

// call keeps the server's error code so the page can say what went wrong.
const call = dashboardJSON((code) => new KeyError(code));

export async function getKeys(): Promise<KeyList> {
  return decodeKeyList(await call("/api/v1/keys", "GET"));
}
export async function createKey(input: KeyInput): Promise<KeyLink> {
  return decodeKeyLink(await call("/api/v1/keys", "POST", input));
}
export async function updateKey(id: number, input: KeyInput): Promise<Key> {
  return decodeKey(await call(`/api/v1/keys/${id}`, "PUT", input));
}
export async function rotateKey(id: number): Promise<KeyLink> {
  return decodeKeyLink(await call(`/api/v1/keys/${id}/rotate`, "POST"));
}
export async function deleteKey(id: number): Promise<void> {
  await call(`/api/v1/keys/${id}`, "DELETE");
}

/** The input that saves a key as it stands, keeping its revision. */
export function keyInput(j: Key): KeyInput {
  return {
    name: j.name,
    preset: j.preset,
    permissions: j.permissions,
    expires_at: j.expires_at,
    all_players: j.all_players,
    players: j.players,
    all_cards: j.all_cards,
    cards: j.cards,
    schedule: j.schedule,
    paused: j.paused,
    origins: j.origins,
    people: j.people,
    people_ids: j.people_ids,
    theme: j.theme,
    revision: j.revision,
  };
}

/** A new key's defaults: every player, the whole library, the starting point's permissions,
 * always open, never expiring, everyone's profile and the device's own look. */
export function newKey(preset: Preset, presets: readonly KeyPreset[]): KeyInput {
  const permissions = presets.find((item) => item.id === preset)?.permissions ?? [];
  return {
    name: "",
    preset,
    permissions: [...permissions],
    expires_at: 0,
    all_players: true,
    players: [],
    all_cards: true,
    cards: [],
    schedule: [],
    paused: false,
    origins: [],
    people: "all",
    people_ids: [],
    theme: "system",
    revision: 0,
  };
}

/** Parses dashboard addresses typed one per line; null when one is not a web origin. */
export function parseOrigins(textValue: string): string[] | null {
  const out: string[] = [];
  for (const line of textValue
    .split(/\s+/)
    .map((item) => item.trim().toLowerCase().replace(/\/$/, ""))
    .filter(Boolean)) {
    let url: URL;
    try {
      url = new URL(line);
    } catch {
      return null;
    }
    if ((url.protocol !== "http:" && url.protocol !== "https:") || url.origin !== line) return null;
    if (!out.includes(line)) out.push(line);
  }
  return out;
}

/** Minutes after midnight as "HH:MM", and back; 1440 reads as "24:00". */
export function clock(minutes: number): string {
  return `${String(Math.floor(minutes / 60)).padStart(2, "0")}:${String(minutes % 60).padStart(2, "0")}`;
}
export function minutes(value: string): number | null {
  const match = /^(\d{2}):(\d{2})$/.exec(value);
  if (!match) return null;
  const total = Number(match[1]) * 60 + Number(match[2]);
  return Number(match[2]) < 60 && total <= 1440 ? total : null;
}
