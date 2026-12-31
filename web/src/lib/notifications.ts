// Household alerts: channels the self-hoster already runs, quiet hours and the
// charging nudge. The server never returns a channel's address or token, only its host.
import { dashboardJSON, record } from "./api";
import type { Battery, Channel, Input, Notifications, Settings } from "./api/types.gen";

// Kinds a parent adds by address; a Web Push channel is added by the browser itself.
export const CHANNEL_KINDS = ["ntfy", "webhook", "apprise"] as const;
export type ChannelKind = (typeof CHANNEL_KINDS)[number];
const KINDS = [...CHANNEL_KINDS, "webpush"];
export const EVENTS = [
  "battery_level",
  "battery_evening",
  "battery_morning",
  "system",
  "routine_stream",
  "review_ready",
] as const;
/** What a new channel starts with: a review is a treat, not a warning, so it is asked for. */
export const STARTING_EVENTS: readonly string[] = EVENTS.filter(
  (event) => event !== "review_ready",
);
export const MAX_LEVELS = 5;
const STATUSES = [
  "",
  "sent",
  "unreachable",
  "timeout",
  "rejected",
  "server_error",
  "http_429",
  "invalid_channel",
  "gone",
];

export class NotificationError extends Error {
  constructor(readonly code: string) {
    super(code);
  }
}

function integer(value: unknown, min: number, max: number): number {
  if (typeof value !== "number" || !Number.isSafeInteger(value) || value < min || value > max)
    throw new Error("invalid_response");
  return value;
}

function flag(value: unknown): boolean {
  if (typeof value !== "boolean") throw new Error("invalid_response");
  return value;
}

function text(value: unknown, max: number, allowed?: readonly string[]): string {
  if (typeof value !== "string" || value.length > max || (allowed && !allowed.includes(value)))
    throw new Error("invalid_response");
  return value;
}

function events(value: unknown): string[] {
  if (!Array.isArray(value) || value.length > EVENTS.length) throw new Error("invalid_response");
  return value.map((event) => text(event, 40, EVENTS));
}

export function decodeChannel(value: unknown): Channel {
  const row = record(value);
  return {
    id: integer(row["id"], 1, Number.MAX_SAFE_INTEGER),
    kind: text(row["kind"], 20, KINDS),
    name: text(row["name"], 60),
    enabled: flag(row["enabled"]),
    events: events(row["events"]),
    host: text(row["host"], 255),
    has_token: flag(row["has_token"]),
    endpoint_id: text(row["endpoint_id"], 64),
    revision: integer(row["revision"], 1, Number.MAX_SAFE_INTEGER),
    last_status: text(row["last_status"], 40, STATUSES),
    last_at: integer(row["last_at"], 0, Number.MAX_SAFE_INTEGER),
  };
}

// levels are the household's battery alert levels: distinct percentages, 1-99.
function levels(value: unknown): number[] {
  if (value === null) return [];
  if (!Array.isArray(value) || value.length > MAX_LEVELS) throw new Error("invalid_response");
  const list = value.map((v) => integer(v, 1, 99));
  if (new Set(list).size !== list.length) throw new Error("invalid_response");
  return list;
}

export function decodeSettings(value: unknown): Settings {
  const row = record(value);
  const b = record(row["battery"]);
  const battery: Battery = {
    enabled: flag(b["enabled"]),
    threshold: integer(b["threshold"], 5, 95),
    evening: integer(b["evening"], 0, 1439),
    morning: integer(b["morning"], 0, 1439),
    levels: levels(b["levels"]),
  };
  return {
    quiet_start: integer(row["quiet_start"], 0, 23),
    quiet_end: integer(row["quiet_end"], 0, 23),
    battery,
  };
}

export function decodeNotifications(value: unknown): Notifications {
  const row = record(value);
  if (!Array.isArray(row["channels"])) throw new Error("invalid_response");
  return {
    settings: decodeSettings(row["settings"]),
    channels: row["channels"].map(decodeChannel),
    events: events(row["events"]),
    push_key: text(row["push_key"], 200),
  };
}

// call keeps the server's error code so the page can say what went wrong. Every change
// carries a JSON body, which the request guard requires of mutations.
const call = dashboardJSON((code) => new NotificationError(code));

export async function getNotifications(): Promise<Notifications> {
  return decodeNotifications(await call("/api/v1/notifications", "GET"));
}
export async function saveNotificationSettings(settings: Settings): Promise<Settings> {
  return decodeSettings(await call("/api/v1/notifications/settings", "PUT", settings));
}
export async function createChannel(input: Input): Promise<Channel> {
  return decodeChannel(await call("/api/v1/notifications/channels", "POST", input));
}
export async function updateChannel(id: number, input: Input): Promise<Channel> {
  return decodeChannel(await call(`/api/v1/notifications/channels/${id}`, "PUT", input));
}
export async function deleteChannel(id: number): Promise<void> {
  await call(`/api/v1/notifications/channels/${id}`, "DELETE");
}
export async function testChannel(id: number): Promise<Channel> {
  return decodeChannel(await call(`/api/v1/notifications/channels/${id}/test`, "POST"));
}

// Minutes after midnight to and from an <input type="time"> value.
export function clockValue(minutes: number): string {
  return `${String(Math.floor(minutes / 60)).padStart(2, "0")}:${String(minutes % 60).padStart(2, "0")}`;
}
export function minutesOf(value: string): number | null {
  const match = /^([01]\d|2[0-3]):([0-5]\d)$/.exec(value);
  return match ? Number(match[1]) * 60 + Number(match[2]) : null;
}
