import { durationText } from "./format";
import type { PlayerView } from "./api/types.gen";
import { m } from "./paraglide/messages.js";
import { activeVolumeMax, type DayNightFacts } from "./day-night";
import { isLocalArtwork } from "./artwork";
import { isWebIconPath } from "./streams";

/**
 * The dashboard's own link to this player dropped, which says nothing about the player itself.
 * A player that is merely asleep keeps a connected session and is "Off or asleep".
 */
export function sessionLost(player: PlayerView): boolean {
  return player.connection === "offline" && player.mqtt_session === "disconnected";
}

export function playerState(player: PlayerView): string {
  if (sessionLost(player)) return m.player_not_connected();
  if (player.connection === "offline") return m.player_offline();
  if (player.connection !== "online") return m.player_connection_unknown();
  if (player.playback === "playing") return m.player_playing();
  if (player.playback === "paused") return m.player_paused();
  return m.player_online();
}

export function volumeLimitLabel(player: DayNightFacts): string {
  const max = activeVolumeMax(player);
  if (max === null || max === 16) return "";
  return player.volume_max === null ? m.volume_saved_max({ max }) : m.volume_max_now({ max });
}

// Display steps can outlive command admission. Never use this derived value
// to enable mutations: the server's fresh volume_step remains authoritative.
export function displayedVolume(player: Pick<PlayerView, "volume">): number | null {
  if (player.volume === null) return null;
  return Math.round((player.volume * 16) / 100);
}

/** The label the player draws for a chapter or track: short plain text, or "" for none. */
export function playerLabel(value: unknown): string {
  if (value === undefined || value === "") return "";
  if (
    typeof value !== "string" ||
    [...value].length > 16 ||
    /\p{Cc}/u.test(value) ||
    value.trim() !== value
  )
    throw new Error("invalid_response");
  return value;
}

/** How a row names the playing item: "Chapter" and the label the player draws, as it draws it. */
export function chapterText(label: string): string {
  return label ? m.player_chapter({ number: label }) : "";
}

export function safeArtwork(value: unknown): string {
  if (value === undefined || value === "") return "";
  if (typeof value !== "string" || value.length > 2048) throw new Error("invalid_response");
  if (isLocalArtwork(value) || isWebIconPath(value)) return value;
  const url = new URL(value);
  if (
    url.protocol !== "https:" ||
    !url.hostname.endsWith(".yotoplay.com") ||
    url.username ||
    url.password ||
    url.search ||
    url.hash ||
    url.port
  )
    throw new Error("invalid_response");
  return url.href;
}

export function presentation(
  row: Record<string, unknown>,
  online: boolean,
): Pick<
  PlayerView,
  | "chapter_title"
  | "chapter_number"
  | "chapter_label"
  | "cover_url"
  | "icon_url"
  | "slot_card_title"
  | "slot_cover_url"
  | "card_inserted"
  | "position"
  | "duration"
> {
  const title = row["chapter_title"] ?? "";
  const slot = row["slot_card_title"] ?? "";
  const number = row["chapter_number"] ?? 0;
  const inserted = row["card_inserted"] ?? false;
  validText(title);
  validText(slot);
  if (
    typeof number !== "number" ||
    !Number.isInteger(number) ||
    number < 0 ||
    number > 1000 ||
    typeof inserted !== "boolean"
  )
    throw new Error("invalid_response");
  if (!online && inserted) throw new Error("invalid_response");
  return {
    chapter_title: title,
    chapter_number: number,
    chapter_label: online ? playerLabel(row["chapter_label"]) : "",
    slot_card_title: slot,
    card_inserted: inserted,
    cover_url: safeArtwork(row["cover_url"]),
    icon_url: safeArtwork(row["icon_url"]),
    slot_cover_url: safeArtwork(row["slot_cover_url"]),
    position: seconds(row["position"]),
    duration: seconds(row["duration"]),
  };
}

function validText(value: unknown): asserts value is string {
  if (typeof value !== "string" || value.length > 512) throw new Error("invalid_response");
}

function seconds(value: unknown): number | null {
  if (value === undefined || value === null) return null;
  if (typeof value !== "number" || !Number.isSafeInteger(value) || value < 0)
    throw new Error("invalid_response");
  return value;
}

export function elapsed(value: number): string {
  return durationText(value, "seek");
}

/**
 * The position to show between reports: while playing it counts on from the last report,
 * never past the track's end. Each new report replaces it, so drift corrects itself.
 */
export function livePosition(
  reported: number,
  duration: number,
  playing: boolean,
  sinceReportMs: number,
): number {
  if (!playing || sinceReportMs <= 0) return Math.min(reported, duration);
  return Math.min(reported + Math.floor(sinceReportMs / 1000), duration);
}

/** A custom sleep timer in whole minutes, 1 to 720 (the twelve-hour limit), as seconds; else null. */
export function sleepMinutesSeconds(value: unknown): number | null {
  if (typeof value !== "number" || !Number.isInteger(value) || value < 1 || value > 720)
    return null;
  return value * 60;
}

/** Seconds left on the player's sleep timer at now, counted down from its latest report, so
 *  every place that shows it agrees between the player's reports (every 5-6 s). */
export function sleepLeft(
  player: Pick<
    PlayerView,
    "sleep_timer_active" | "sleep_timer_seconds" | "sleep_timer_observed_at"
  >,
  now: number,
): number | null {
  if (player.sleep_timer_active !== true || player.sleep_timer_seconds === null) return null;
  return Math.max(
    0,
    player.sleep_timer_seconds -
      Math.max(0, Math.floor((now - player.sleep_timer_observed_at) / 1000)),
  );
}
