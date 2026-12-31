import { validCardID } from "./card-id";
// Stream tracks and web-address icons. The browser names a card, chapter and track; the
// server looks the address up in the saved card. Only Listen returns an address, for the
// parent's own device, and the browser never checks a stream itself.
import type { CardStreamHealth, StreamListen, StreamStatus } from "./api/types.gen";
import { record } from "./api";
import { m } from "./paraglide/messages.js";

const STATUSES = ["up", "down", "not_audio", "unsupported"] as const;
const WEB_ICON =
  /^\/api\/v1\/cards\/[A-Za-z0-9]{1,32}\/web-icon\?chapter=[^&#\s]{1,400}(&track=[^&#\s]{1,400})?$/;

export function webIconPath(card: string, chapter: string, track = ""): string {
  const query = new URLSearchParams({ chapter });
  if (track) query.set("track", track);
  return `/api/v1/cards/${encodeURIComponent(card)}/web-icon?${query.toString()}`;
}

export function isWebIconPath(value: string): boolean {
  return value.length <= 1024 && WEB_ICON.test(value);
}

function streamRequest(
  card: string,
  action: "check" | "listen",
  body: object,
  signal?: AbortSignal,
): Promise<Response> {
  return fetch(`/api/v1/cards/${encodeURIComponent(card)}/streams/${action}`, {
    method: "POST",
    credentials: "same-origin",
    cache: "no-store",
    signal: signal ?? null,
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
}

export async function checkStream(
  card: string,
  chapter: string,
  track: string,
  fresh: boolean,
  signal?: AbortSignal,
): Promise<StreamStatus> {
  const response = await streamRequest(
    card,
    "check",
    { chapter_key: chapter, track_key: track, ...(fresh ? { fresh } : {}) },
    signal,
  );
  if (!response.ok) throw new Error("stream_unavailable");
  return decodeStreamStatus(await response.json());
}

export async function listenStream(
  card: string,
  chapter: string,
  track: string,
  signal?: AbortSignal,
): Promise<StreamListen> {
  const response = await streamRequest(
    card,
    "listen",
    { chapter_key: chapter, track_key: track },
    signal,
  );
  if (!response.ok) throw new Error("stream_unavailable");
  const row = record(await response.json());
  const url = row["url"];
  if (
    typeof url !== "string" ||
    url.length > 4096 ||
    typeof row["inline"] !== "boolean" ||
    typeof row["home_network"] !== "boolean"
  )
    throw new Error("invalid_response");
  const parsed = new URL(url);
  if (parsed.protocol !== "https:" && parsed.protocol !== "http:")
    throw new Error("invalid_response");
  return {
    url: parsed.href,
    inline: row["inline"] && parsed.protocol === "https:",
    home_network: row["home_network"],
  };
}

export function decodeStreamStatus(value: unknown): StreamStatus {
  const row = record(value);
  const status = row["status"];
  const text = (key: string) => {
    const field = row[key];
    if (typeof field !== "string" || field.length > 32) throw new Error("invalid_response");
    return field;
  };
  const flag = (key: string) => {
    const field = row[key];
    if (typeof field !== "boolean") throw new Error("invalid_response");
    return field;
  };
  const count = (key: string) => {
    const field = row[key];
    if (typeof field !== "number" || !Number.isSafeInteger(field) || field < 0)
      throw new Error("invalid_response");
    return field;
  };
  if (typeof status !== "string" || !(STATUSES as readonly string[]).includes(status))
    throw new Error("invalid_response");
  return {
    status,
    reason: text("reason"),
    format: text("format"),
    http_status: count("http_status"),
    icy: flag("icy"),
    playlist: flag("playlist"),
    head_failed: flag("head_failed"),
    home_network: flag("home_network"),
    checked_at: count("checked_at"),
    played_at: count("played_at"),
  };
}

/** One short line for a status pill. */
export function streamSummary(
  status: Pick<StreamStatus, "status" | "reason" | "format" | "http_status">,
): string {
  if (status.status === "up")
    return status.format
      ? m.stream_up_format({ format: status.format.toUpperCase() })
      : m.stream_up();
  if (status.status === "unsupported")
    return status.reason === "hls" ? m.stream_unsupported_hls() : m.stream_unsupported();
  if (status.status === "not_audio") return m.stream_not_audio();
  switch (status.reason) {
    case "timeout":
      return m.stream_down_timeout();
    case "dns":
      return m.stream_down_dns();
    case "tls":
      return m.stream_down_tls();
    case "blocked":
      return m.stream_down_blocked();
    case "http_status":
      return m.stream_down_http({ code: String(status.http_status) });
    default:
      return m.stream_down();
  }
}

/** Elapsed seconds since the player began streaming, or null when it is not streaming. */
export function streamElapsed(since: number, now: number): number | null {
  return since > 0 && now >= since ? Math.floor((now - since) / 1000) : null;
}

export const STREAM_LIMIT_CHOICES = [0, 15, 30, 45, 60, 90, 120] as const;

function decodeLimit(value: unknown): number {
  const minutes = record(value)["minutes"];
  if (typeof minutes !== "number" || !Number.isSafeInteger(minutes) || minutes < 0 || minutes > 240)
    throw new Error("invalid_response");
  return minutes;
}

export async function getStreamLimit(card: string, signal?: AbortSignal): Promise<number> {
  const response = await fetch(`/api/v1/cards/${encodeURIComponent(card)}/stream-limit`, {
    credentials: "same-origin",
    cache: "no-store",
    signal: signal ?? null,
  });
  if (!response.ok) throw new Error("stream_limit_unavailable");
  return decodeLimit(await response.json());
}

export async function setStreamLimit(card: string, minutes: number): Promise<number> {
  const response = await fetch(`/api/v1/cards/${encodeURIComponent(card)}/stream-limit`, {
    method: "PUT",
    credentials: "same-origin",
    cache: "no-store",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ minutes }),
  });
  if (!response.ok) throw new Error("stream_limit_unavailable");
  return decodeLimit(await response.json());
}

async function libraryStreams(method: "GET" | "POST"): Promise<CardStreamHealth[]> {
  const response = await fetch(
    method === "GET" ? "/api/v1/library/streams" : "/api/v1/library/streams/check",
    { method, credentials: "same-origin", cache: "no-store" },
  );
  if (!response.ok) throw new Error("stream_unavailable");
  const cards = record(await response.json())["cards"];
  if (!Array.isArray(cards) || cards.length > 10000) throw new Error("invalid_response");
  return cards.map((value: unknown): CardStreamHealth => {
    const row = record(value);
    const id = row["card_id"];
    if (typeof id !== "string" || !validCardID(id)) throw new Error("invalid_response");
    const count = (key: string) => {
      const field = row[key];
      if (typeof field !== "number" || !Number.isSafeInteger(field) || field < 0)
        throw new Error("invalid_response");
      return field;
    };
    return {
      card_id: id,
      streams: count("streams"),
      problems: count("problems"),
      unchecked: count("unchecked"),
      checked_at: count("checked_at"),
      played_at: count("played_at"),
    };
  });
}

/** Library stream badges from the server's latest results; nothing is checked. */
export const getLibraryStreams = () => libraryStreams("GET");
/** Checks every stream track in the library now (bounded on the server), then summarises. */
export const checkLibraryStreams = () => libraryStreams("POST");
