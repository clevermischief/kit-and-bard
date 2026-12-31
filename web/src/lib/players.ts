import { validCardID } from "./card-id";
import { record, request } from "./api";
import type { PlayerList, PlayerView } from "./api/types.gen";
import { presentation, safeArtwork } from "./player-presentation";
import { decodeShellColour } from "./player-colours";
import { decodeDayNight } from "./day-night";
import { savedHeadphoneLimit } from "./headphone-limit";
import { decodeSession } from "./player-session";

function text(row: Record<string, unknown>, key: string): string {
  const value = row[key];
  if (typeof value !== "string" || value.length > 512) throw new Error("invalid_response");
  return value;
}

function choice(row: Record<string, unknown>, key: string, choices: string[]): string {
  const value = text(row, key);
  if (!choices.includes(value)) throw new Error("invalid_response");
  return value;
}

function percent(value: unknown): number | null {
  if (value === null) return null;
  if (typeof value !== "number" || !Number.isInteger(value) || value < 0 || value > 100)
    throw new Error("invalid_response");
  return value;
}

function flag(row: Record<string, unknown>, key: string): boolean {
  const value = row[key];
  if (typeof value !== "boolean") throw new Error("invalid_response");
  return value;
}

function timerSeconds(value: unknown): number | null {
  if (value === null) return null;
  if (typeof value !== "number" || !Number.isInteger(value) || value < 0 || value > 43200)
    throw new Error("invalid_response");
  return value;
}

function sleepState(
  row: Record<string, unknown>,
  connection: string,
): Pick<PlayerView, "sleep_timer_active" | "sleep_timer_seconds" | "sleep_timer_observed_at"> {
  const active = row["sleep_timer_active"];
  const seconds = timerSeconds(row["sleep_timer_seconds"]);
  const at = row["sleep_timer_observed_at"];
  if (active !== null && typeof active !== "boolean") throw new Error("invalid_response");
  if (typeof at !== "number" || !Number.isSafeInteger(at) || at < 0 || at > 8640000000000000)
    throw new Error("invalid_response");
  if (connection !== "online" && (active !== null || seconds !== null || at !== 0))
    throw new Error("invalid_response");
  if (active !== true && seconds !== null) throw new Error("invalid_response");
  return { sleep_timer_active: active, sleep_timer_seconds: seconds, sleep_timer_observed_at: at };
}

function controls(
  row: Record<string, unknown>,
  connection: string,
): Pick<PlayerView, "control_revision" | "can_control_playback" | "can_refresh" | "volume_step"> {
  const revision = text(row, "control_revision");
  const step = row["volume_step"];
  const playback = flag(row, "can_control_playback");
  if (revision !== "" && !/^[a-f0-9]{64}$/.test(revision)) throw new Error("invalid_response");
  if (
    step !== null &&
    (typeof step !== "number" || !Number.isInteger(step) || step < 0 || step > 16)
  )
    throw new Error("invalid_response");
  if ((playback || step !== null) && (connection !== "online" || !revision))
    throw new Error("invalid_response");
  return {
    control_revision: revision,
    can_control_playback: playback,
    can_refresh: flag(row, "can_refresh"),
    volume_step: step,
  };
}

function decodePlayer(value: unknown): PlayerView {
  const row = record(value);
  const positionAt = positionClock(row);
  const observed = row["observed_at"];
  const charging = row["charging"];
  if (
    typeof observed !== "number" ||
    !Number.isSafeInteger(observed) ||
    observed < 0 ||
    observed > 8640000000000000
  )
    throw new Error("invalid_response");
  if (charging !== null && typeof charging !== "boolean") throw new Error("invalid_response");
  const id = text(row, "id");
  if (!id) throw new Error("invalid_response");
  const connection = choice(row, "connection", ["online", "offline", "unknown"]);
  const light = flag(row, "can_control_light");
  const model = text(row, "model");
  if (light && (model !== "v3" || connection !== "online" || !row["control_revision"]))
    throw new Error("invalid_response");
  return {
    last_message_at: diagnosticClock(row["last_message_at"]),
    last_update_at: diagnosticClock(row["last_update_at"]),
    mqtt_session: diagnosticSession(row["mqtt_session"]),
    position_observed_at: positionAt,
    ...cardSelection(row),
    ...headphoneStatus(row, connection),
    can_start_card: startAllowed(row, connection),
    id,
    name: text(row, "name"),
    model,
    shell_colour: decodeShellColour(row["shell_colour"]),
    connection,
    ...controls(row, connection),
    ...decodeDayNight(row, connection === "online"),
    ...sleepState(row, connection),
    ...presentation(row, connection === "online"),
    can_control_light: light,
    playback: choice(row, "playback", ["playing", "paused", "stopped", "unknown"]),
    card_presence: choice(row, "card_presence", ["physical", "remote", "alarm", "none", "unknown"]),
    card_title: text(row, "card_title"),
    last_card: text(row, "last_card"),
    last_cover_url: safeArtwork(row["last_cover_url"]),
    track_title: text(row, "track_title"),
    battery: percent(row["battery"]),
    charging,
    volume: percent(row["volume"]),
    observed_at: observed,
    stream: (row["stream"] ?? false) === true,
    streaming_since: diagnosticClock(row["streaming_since"]),
    // What a connected service says is playing counts only while the player itself is on that stream.
    session:
      connection === "online" && row["stream"] === true ? decodeSession(row["session"]) : null,
  };
}

function headphoneStatus(
  row: Record<string, unknown>,
  connection: string,
): Pick<PlayerView, "headphone_connection" | "headphone_volume_limited"> {
  const reported = row["headphone_connection"];
  const known =
    reported === "wired" || reported === "bluetooth" || reported === "both" || reported === "none";
  return {
    headphone_connection: connection === "online" && known ? reported : "",
    headphone_volume_limited: savedHeadphoneLimit(row["headphone_volume_limited"]),
  };
}

function diagnosticClock(value: unknown): number {
  if (value === undefined) return 0;
  if (
    typeof value !== "number" ||
    !Number.isSafeInteger(value) ||
    value < 0 ||
    value > 8640000000000000
  )
    throw new Error("invalid_response");
  return value;
}

function diagnosticSession(value: unknown): string {
  if (value === undefined || value === "") return "";
  if (value !== "connected" && value !== "disconnected") throw new Error("invalid_response");
  return value;
}

function positionClock(row: Record<string, unknown>): number {
  const value = row["position_observed_at"] ?? 0;
  if (
    typeof value !== "number" ||
    !Number.isSafeInteger(value) ||
    value < 0 ||
    value > 253402300799999
  )
    throw new Error("invalid_response");
  return value;
}

function optionalSelectionText(row: Record<string, unknown>, key: string): string {
  return row[key] === undefined ? "" : text(row, key);
}

function cardSelection(row: Record<string, unknown>) {
  const active = optionalSelectionText(row, "active_card_id");
  const display = optionalSelectionText(row, "display_card_id") || active;
  const last = optionalSelectionText(row, "last_card_id");
  if ((display && !validCardID(display)) || (last && !validCardID(last)))
    throw new Error("invalid_response");
  return {
    display_card_id: display,
    last_card_id: last,
    active_card_id: active,
    active_chapter_key: optionalSelectionText(row, "active_chapter_key"),
    active_track_key: optionalSelectionText(row, "active_track_key"),
  };
}

function startAllowed(row: Record<string, unknown>, connection: string): boolean {
  if (row["can_start_card"] === undefined) return false;
  const value = flag(row, "can_start_card");
  if (value && connection !== "online") throw new Error("invalid_response");
  return value;
}

export function decodePlayers(value: unknown): PlayerList {
  const row = record(value);
  const status = choice(row, "status", ["ready", "not_linked", "needs_sign_in", "unavailable"]);
  if (!Array.isArray(row["players"]) || row["players"].length > 100)
    throw new Error("invalid_response");
  const players = row["players"].map((entry: unknown) => decodePlayer(entry));
  if (
    new Set(players.map((p) => p.id)).size !== players.length ||
    (status !== "ready" && players.length > 0)
  )
    throw new Error("invalid_response");
  return { status, players };
}

export async function getPlayers(): Promise<PlayerList> {
  return decodePlayers(await request("/api/v1/players"));
}

// A missing/stopped active card cannot prove that the physical slot is empty.
// Historical data never inherits a current physical-card or playback claim.
export function displayedCard(player: PlayerView): { kind: string; title: string } {
  if (player.connection === "online" && player.card_presence === "alarm")
    return { kind: "alarm", title: player.card_title };
  if (player.playback === "stopped" && (player.last_card || player.last_card_id))
    return { kind: "last", title: player.last_card };
  if (player.connection === "online" && player.card_title) {
    if (player.card_presence === "physical") return { kind: "physical", title: player.card_title };
    if (player.card_presence === "remote") return { kind: "remote", title: player.card_title };
  }
  if (player.connection === "online" && player.playback === "playing" && player.display_card_id) {
    return { kind: "playing", title: player.card_title };
  }
  if (player.last_card || player.last_card_id) return { kind: "last", title: player.last_card };
  return { kind: "unknown", title: "" };
}
