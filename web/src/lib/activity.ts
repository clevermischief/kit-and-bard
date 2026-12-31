import { record } from "./api";
import type { ActivityDays, DailySession, PlayerView } from "./api/types.gen";
import { decodeEntry } from "./history";
import { m } from "./paraglide/messages.js";

export function playbackSourceLabel(source: string | undefined): string {
  switch (source) {
    case "physical":
      return m.activity_source_physical();
    case "kit_and_bard":
      return m.activity_source_kit_and_bard();
    default:
      return m.activity_source_player_assumed();
  }
}

function time(value: unknown): number {
  if (
    typeof value !== "number" ||
    !Number.isSafeInteger(value) ||
    value < 0 ||
    value > 253402300799999
  )
    throw new Error("invalid_response");
  return value;
}

function dailySession(value: unknown): DailySession {
  const row = record(value),
    session = record(row["session"]);
  const day = row["day"],
    id = session["id"],
    source = session["source"];
  const started_at = time(session["started_at"]),
    ended_at = time(session["ended_at"]);
  if (
    typeof day !== "string" ||
    !/^\d{4}-\d{2}-\d{2}$/.test(day) ||
    typeof id !== "string" ||
    typeof source !== "string" ||
    ended_at < started_at ||
    !Array.isArray(session["entries"]) ||
    !session["entries"].length
  )
    throw new Error("invalid_response");
  return {
    day,
    session: { id, source, started_at, ended_at, entries: session["entries"].map(decodeEntry) },
  };
}

export async function getActivityDays(query: string, signal: AbortSignal): Promise<ActivityDays> {
  const response = await fetch(`/api/v1/history/sessions?${query}`, {
    signal,
    credentials: "same-origin",
    cache: "no-store",
  });
  if (!response.ok)
    throw new Error(response.status === 413 ? "history_report_too_large" : "history_unavailable");
  const row = record((await response.json()) as unknown);
  if (
    typeof row["timezone"] !== "string" ||
    !Array.isArray(row["sessions"]) ||
    row["sessions"].length > 100000
  )
    throw new Error("invalid_response");
  new Intl.DateTimeFormat(undefined, { timeZone: row["timezone"] });
  return { timezone: row["timezone"], sessions: row["sessions"].map(dailySession) };
}

export function activityDayGroups(data: ActivityDays): { day: string; rows: DailySession[] }[] {
  const groups = new Map<string, DailySession[]>();
  for (const row of data.sessions) {
    const day = groups.get(row.day);
    if (day) day.push(row);
    else groups.set(row.day, [row]);
  }
  return [...groups].map(([day, rows]) => ({ day, rows }));
}

export function activeActivityRows(
  rows: DailySession[],
  players: PlayerView[],
  now: number,
): Set<DailySession> {
  const active = new Set<DailySession>();
  for (const player of players) {
    if (player.connection !== "online" || player.playback !== "playing") continue;
    const card = player.display_card_id || player.active_card_id;
    const first = rows.find((row) => row.session.entries[0]?.player_id === player.id);
    if (first?.session.entries[0]?.card_id === card && now - first.session.ended_at < 150000)
      active.add(first);
  }
  return active;
}
