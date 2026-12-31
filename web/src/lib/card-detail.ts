import { durationText } from "./format";
import type {
  CardAttribute,
  CardChapter,
  CardDetail,
  CardTrack,
  PlayerView,
} from "./api/types.gen";
import { record } from "./api";
import { decodeLibraryCard, libraryArtwork } from "./library";
import { m } from "./paraglide/messages.js";
import { playerLabel } from "./player-presentation";

function text(row: Record<string, unknown>, key: string, maximum = 512): string {
  const value = row[key];
  if (typeof value !== "string" || value.length > maximum) throw new Error("invalid_response");
  return value;
}
function duration(value: unknown): number | null {
  if (value === null) return null;
  if (
    typeof value !== "number" ||
    !Number.isSafeInteger(value) ||
    value < 0 ||
    value > 315360000000
  )
    throw new Error("invalid_response");
  return value;
}
function icon(value: unknown): string {
  if (value === "") return "";
  if (typeof value !== "string" || value.length > 2048) throw new Error("invalid_response");
  return libraryArtwork(value);
}
function track(value: unknown): CardTrack {
  const row = record(value);
  const type = row["type"] ?? "";
  if (type !== "" && type !== "stream") throw new Error("invalid_response");
  const format = row["format"] ?? "",
    web = row["web_icon"] ?? false,
    label = playerLabel(row["label"]);
  if (typeof format !== "string" || !/^[a-z0-9]{0,8}$/.test(format) || typeof web !== "boolean")
    throw new Error("invalid_response");
  return {
    ...(type ? { type } : {}),
    key: text(row, "key", 128),
    title: text(row, "title"),
    icon_url: icon(row["icon_url"]),
    duration: duration(row["duration"]),
    ...(format ? { format } : {}),
    ...(web ? { web_icon: true } : {}),
    ...(label ? { label } : {}),
  };
}
function chapter(value: unknown): CardChapter {
  const row = record(value);
  if (!Array.isArray(row["tracks"]) || row["tracks"].length > 10000)
    throw new Error("invalid_response");
  return { ...track(value), tracks: row["tracks"].map(track) };
}
export function decodeCardDetail(value: unknown): CardDetail {
  const row = record(value),
    revision = text(row, "revision", 64);
  if (
    !/^[a-f0-9]{64}$/.test(revision) ||
    typeof row["contents_available"] !== "boolean" ||
    !Array.isArray(row["chapters"]) ||
    row["chapters"].length > 1000 ||
    !Array.isArray(row["metadata"]) ||
    row["metadata"].length > 64
  )
    throw new Error("invalid_response");
  const chapters = row["chapters"].map(chapter);
  if (chapters.reduce((sum, ch) => sum + ch.tracks.length, 0) > 10000)
    throw new Error("invalid_response");
  const metadata = row["metadata"].map((value: unknown): CardAttribute => {
    const field = record(value);
    return { key: text(field, "key", 64), value: text(field, "value", 2048) };
  });
  return {
    card: decodeLibraryCard(row["card"]),
    chapters,
    metadata,
    contents_available: row["contents_available"],
    revision,
  };
}

export async function getCardDetail(id: string, signal: AbortSignal): Promise<CardDetail> {
  const response = await fetch(`/api/v1/cards/${encodeURIComponent(id)}`, {
    credentials: "same-origin",
    cache: "no-store",
    signal,
  });
  if (response.status === 404) throw new Error("card_not_available");
  if (!response.ok) throw new Error("card_unavailable");
  const value: unknown = await response.json();
  const detail = decodeCardDetail(value);
  if (detail.card.id !== id) throw new Error("invalid_response");
  return detail;
}

export function cardRuntime(value: number | null): string {
  return value === null ? m.card_unknown() : durationText(value, "inspector");
}

export function cardPlayObserved(
  player: PlayerView,
  pending: { revision: string; card: string; chapter: string; track: string },
): boolean {
  return (
    player.connection === "online" &&
    player.can_start_card &&
    player.control_revision !== pending.revision &&
    player.playback === "playing" &&
    player.active_card_id === pending.card &&
    (!pending.chapter || player.active_chapter_key === pending.chapter) &&
    (!pending.track || player.active_track_key === pending.track)
  );
}

// Fleet order already reflects saved household preferences. Unknown playback
// is not evidence of an idle player; use it only in the online fallback.
export function defaultCardPlayer(players: PlayerView[], remembered = ""): string {
  const online = players.filter((player) => player.connection === "online");
  if (online.some((player) => player.id === remembered)) return remembered;
  return (
    (
      online.find((player) => player.playback === "stopped" || player.playback === "paused") ??
      online[0]
    )?.id ?? ""
  );
}

// The player last chosen for a card, remembered in this browser only. Storage can be missing or
// throw (private windows, blocked site data); the choice is then simply not remembered.
const LAST_PLAYER_KEY = "kb-last-card-player";
export function loadLastCardPlayer(storage: Pick<Storage, "getItem"> | undefined): string {
  try {
    return storage?.getItem(LAST_PLAYER_KEY) ?? "";
  } catch {
    return "";
  }
}
export function saveLastCardPlayer(
  storage: Pick<Storage, "setItem"> | undefined,
  id: string,
): void {
  try {
    storage?.setItem(LAST_PLAYER_KEY, id);
  } catch {
    /* Not remembered. */
  }
}

export async function playCard(
  detail: CardDetail,
  player: PlayerView,
  keys: { chapter: string; track: string },
  signal: AbortSignal,
): Promise<void> {
  const response = await fetch(`/api/v1/cards/${encodeURIComponent(detail.card.id)}/play`, {
    method: "POST",
    credentials: "same-origin",
    signal,
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      player_id: player.id,
      control_revision: player.control_revision,
      detail_revision: detail.revision,
      chapter_key: keys.chapter,
      track_key: keys.track,
    }),
  });
  if (response.status !== 202) throw new Error("card_play_unconfirmed");
  const body = record((await response.json()) as unknown);
  if (body["status"] !== "sent") throw new Error("invalid_response");
}
