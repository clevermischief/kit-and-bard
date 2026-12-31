import { decodeEntry } from "./history";
// Who listened: history entries grouped into listening sessions, a guess from the
// children linked to each player, and the parent's corrections. Never used for picks.
import { dashboardJSON, record } from "./api";
import type { Entry, Heard, HeardSession, HeardSessionsView, Listener } from "./api/types.gen";

export type HeardRange = "today" | "yesterday" | "week";
export type Session = Pick<
  Entry,
  | "id"
  | "player_id"
  | "player_name"
  | "card_id"
  | "card_title"
  | "cover_url"
  | "started_at"
  | "ended_at"
> &
  Pick<HeardSession, "entries" | "day" | "editable">;

type HeardView = Pick<HeardSessionsView, "today" | "yesterday" | "timezone"> & {
  sessions: Session[];
  range: HeardRange;
  saved: Map<string, number[]>;
};

function decodeSession(value: unknown): Session {
  const row = record(value),
    first = decodeEntry(row["first"]);
  const ids = row["entries"],
    day = row["day"],
    start = row["start"],
    end = row["end"],
    editable = row["editable"];
  if (
    !Array.isArray(ids) ||
    !ids.length ||
    !ids.every((id): id is string => typeof id === "string" && !!id && id.length <= 128) ||
    ids[0] !== first.id ||
    typeof day !== "string" ||
    typeof editable !== "boolean" ||
    typeof start !== "number" ||
    typeof end !== "number" ||
    !Number.isSafeInteger(start) ||
    !Number.isSafeInteger(end) ||
    end < start
  )
    throw new Error("invalid_response");
  return {
    id: first.id,
    player_id: first.player_id,
    player_name: first.player_name,
    card_id: first.card_id,
    card_title: first.card_title || first.card_id,
    cover_url: first.cover_url,
    started_at: start,
    ended_at: end,
    entries: ids,
    day,
    editable,
  };
}

const heardJSON = dashboardJSON((code) => new Error(code));

export async function getHeardSessions(
  choice: HeardRange | "auto",
  signal: AbortSignal,
): Promise<HeardView> {
  const row = record(
    await heardJSON("/api/v1/history/listeners/sessions?range=" + choice, "GET", undefined, signal),
  );
  const sessions = row["sessions"],
    range = row["range"],
    today = row["today"],
    yesterday = row["yesterday"],
    timezone = row["timezone"];
  if (
    !Array.isArray(sessions) ||
    (range !== "today" && range !== "yesterday" && range !== "week") ||
    typeof timezone !== "string" ||
    typeof today !== "string" ||
    typeof yesterday !== "string"
  )
    throw new Error("invalid_response");
  return {
    sessions: sessions.map(decodeSession),
    range,
    today,
    yesterday,
    timezone,
    saved: new Map(decodeHeard(row).map((entry) => [entry.entry_id, entry.listeners])),
  };
}

/** The children linked to a player: the guess when nobody has said otherwise. */
export function guess(listeners: readonly Listener[], playerID: string): number[] {
  return listeners
    .filter((listener) => listener.players.includes(playerID))
    .map((listener) => listener.id);
}

/** Who listened to a session: the saved answer for its first corrected entry, or the guess. */
export function whoListened(
  session: Pick<Session, "entries" | "player_id">,
  saved: ReadonlyMap<string, readonly number[]>,
  listeners: readonly Listener[],
): { ids: number[]; guessed: boolean } {
  for (const id of session.entries) {
    const known = saved.get(id);
    if (known) return { ids: [...known], guessed: false };
  }
  return { ids: guess(listeners, session.player_id), guessed: true };
}

export function decodeHeard(value: unknown): Heard[] {
  const row = record(value);
  const entries = row["entries"];
  if (!Array.isArray(entries) || entries.length > 50000) throw new Error("invalid_response");
  return entries.map((item) => {
    const entry = record(item);
    const id = entry["entry_id"],
      ids = entry["listeners"];
    if (
      typeof id !== "string" ||
      !id ||
      id.length > 128 ||
      !Array.isArray(ids) ||
      ids.some((n) => typeof n !== "number" || !Number.isSafeInteger(n) || n < 1)
    )
      throw new Error("invalid_response");
    return { entry_id: id, listeners: ids as number[] };
  });
}

export async function saveHeard(
  entries: readonly string[],
  listeners: readonly number[],
): Promise<void> {
  const response = await fetch("/api/v1/history/listeners", {
    method: "PUT",
    credentials: "same-origin",
    cache: "no-store",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ entries, listeners }),
  });
  if (response.status !== 204) throw new Error("heard_not_saved");
}
