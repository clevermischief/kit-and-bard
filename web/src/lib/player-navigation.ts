import { record } from "./api";
import type { PlayerNavigationReceipt, PlayerNavigationRequest, PlayerView } from "./api/types.gen";

export type NavigationAction = "chapter_next" | "chapter_previous" | "seek";
export class PlayerNavigationError extends Error {
  constructor(readonly kind: "changed" | "unavailable" | "unconfirmed" | "navigation_unavailable") {
    super(kind);
  }
}
export function isNavigation(action: string): action is NavigationAction {
  return ["chapter_next", "chapter_previous", "seek"].includes(action);
}
/** What navigation reads of a player; the jukebox page has the same fields. */
export type NavigationFacts = Pick<
  PlayerView,
  | "connection"
  | "control_revision"
  | "can_control_playback"
  | "can_start_card"
  | "active_card_id"
  | "active_chapter_key"
  | "active_track_key"
  | "card_presence"
  | "duration"
>;

export function navigationEnabled(player: NavigationFacts, action: NavigationAction): boolean {
  if (
    player.connection !== "online" ||
    !player.control_revision ||
    !player.can_control_playback ||
    !player.can_start_card ||
    !player.active_card_id ||
    !player.active_chapter_key ||
    !player.active_track_key ||
    !["physical", "remote"].includes(player.card_presence)
  )
    return false;
  return action !== "seek" || (player.duration !== null && player.duration > 0);
}
function receiptKeys(
  value: unknown,
  before: PlayerView,
): { chapter: string; track: string; seconds: unknown } {
  const row = record(value),
    chapter = row["chapter_key"],
    track = row["track_key"];
  if (
    row["status"] !== "sent" ||
    row["card_id"] !== before.active_card_id ||
    typeof chapter !== "string" ||
    !chapter ||
    chapter.length > 128 ||
    typeof track !== "string" ||
    !track ||
    track.length > 128
  )
    throw new Error("invalid_response");
  return { chapter, track, seconds: row["seconds"] };
}
// A receipt must match what was asked: a seek stays on the track; Next changes chapter;
// Previous restarts the track (seconds 0) or goes back a track or chapter.
function receiptMatches(
  keys: { chapter: string; track: string; seconds: unknown },
  before: PlayerView,
  seconds: number | null,
  previous: boolean,
): boolean {
  const same = keys.chapter === before.active_chapter_key && keys.track === before.active_track_key;
  if (previous && keys.seconds === 0 && same) return true;
  if (keys.seconds !== seconds) return false;
  if (seconds !== null) return same;
  return previous ? !same : keys.chapter !== before.active_chapter_key;
}
export function decodeNavigation(
  value: unknown,
  before: PlayerView,
  seconds: number | null,
  previous = false,
): PlayerNavigationReceipt {
  const keys = receiptKeys(value, before);
  if (!receiptMatches(keys, before, seconds, previous)) throw new Error("invalid_response");
  const restart = previous && keys.seconds === 0;
  return {
    status: "sent",
    card_id: before.active_card_id,
    chapter_key: keys.chapter,
    track_key: keys.track,
    seconds: restart ? 0 : seconds,
  };
}
export async function sendNavigation(
  player: PlayerView,
  action: NavigationAction,
  signal: AbortSignal,
  seconds?: number | null,
): Promise<PlayerNavigationReceipt> {
  const target = action === "seek" ? (seconds ?? null) : null;
  if (
    !navigationEnabled(player, action) ||
    (action === "seek" && (target === null || !Number.isSafeInteger(target) || target < 0))
  )
    throw new PlayerNavigationError("unavailable");
  const body: PlayerNavigationRequest = {
    action:
      action === "chapter_next" ? "next" : action === "chapter_previous" ? "previous" : "seek",
    control_revision: player.control_revision,
  };
  if (target !== null) body.seconds = target;
  const response = await fetch(`/api/v1/players/${encodeURIComponent(player.id)}/navigate`, {
    method: "POST",
    credentials: "same-origin",
    cache: "no-store",
    signal,
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  if (!response.ok) {
    const value: unknown = await response.json();
    if (record(value)["error"] === "chapter_or_position_unavailable")
      throw new PlayerNavigationError("navigation_unavailable");
    throw new PlayerNavigationError(
      response.status === 409 ? "changed" : response.status === 404 ? "unavailable" : "unconfirmed",
    );
  }
  const value: unknown = await response.json();
  return decodeNavigation(value, player, target, action === "chapter_previous");
}
export function navigationObserved(
  player: PlayerView,
  target: PlayerNavigationReceipt | null,
  positionAt: number,
): boolean {
  if (
    !target ||
    !player.can_control_playback ||
    player.playback !== "playing" ||
    player.active_card_id !== target.card_id ||
    player.active_chapter_key !== target.chapter_key ||
    player.active_track_key !== target.track_key
  )
    return false;
  if (target.seconds === null) return true;
  return (
    (player.position_observed_at ?? 0) > positionAt &&
    player.position !== null &&
    player.position >= Math.max(0, target.seconds - 1) &&
    player.position <= target.seconds + 15
  );
}
export function seekSeconds(text: string): number | null {
  if (!/^\d{1,6}:[0-5]\d$/.test(text)) return null;
  const [minutes, seconds] = text.split(":").map(Number);
  const value = (minutes ?? 0) * 60 + (seconds ?? 0);
  return Number.isSafeInteger(value) && value <= 31536000 ? value : null;
}
// The position a -15s / +15s jump asks for. While playing, the last reported position is advanced
// by the time since that report (capped at a minute, so a stale report never sends a wild jump).
// Null when the current track's position or length is unknown. The jump starts playback like any seek.
export function skipTarget(player: PlayerView, delta: number, now: number): number | null {
  if (!navigationEnabled(player, "seek") || player.position === null || player.duration === null)
    return null;
  const since =
    player.playback === "playing" && player.position_observed_at
      ? Math.min(Math.max(0, now - player.position_observed_at), 60000)
      : 0;
  const target = Math.round(player.position + since / 1000 + delta);
  return Math.min(Math.max(0, target), Math.max(0, Math.floor(player.duration) - 1));
}
