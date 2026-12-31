// What a connected service is really playing on a stream track, as a player's tile
// shows it. The server sends each clock as a baseline: where it stood, in milliseconds, at
// observed_at by the server's clock. The page counts on from there by itself, at the
// session's rate, so a tile needs no new report to keep moving.
import type { PlayerSession } from "./api/types.gen";

const MAX_CLOCK = 30 * 24 * 60 * 60 * 1000; // a month: longer than any title

function whole(value: unknown, most: number): number {
  if (typeof value !== "number" || !Number.isSafeInteger(value) || value < 0 || value > most)
    throw new Error("invalid_response");
  return value;
}

function words(value: unknown, most: number): string {
  if (typeof value !== "string" || value.length > most) throw new Error("invalid_response");
  return value;
}

/** Reads the session of one player, or null when it has none. Anything else is refused. */
export function decodeSession(value: unknown): PlayerSession | null {
  if (value === null || value === undefined) return null;
  if (typeof value !== "object" || Array.isArray(value)) throw new Error("invalid_response");
  const row = value as Record<string, unknown>;
  const rate = row["rate"],
    paused = row["paused"];
  if (
    typeof rate !== "number" ||
    !Number.isFinite(rate) ||
    rate <= 0 ||
    rate > 8 ||
    typeof paused !== "boolean"
  )
    throw new Error("invalid_response");
  const position = (key: string) => (row[key] === null ? null : whole(row[key], MAX_CLOCK));
  return {
    listener: words(row["listener"], 200),
    part: whole(row["part"], 2000),
    part_title: words(row["part_title"], 500),
    paused,
    rate,
    observed_at: whole(row["observed_at"], 8640000000000000),
    part_position: position("part_position"),
    part_length: whole(row["part_length"], MAX_CLOCK),
    item_position: position("item_position"),
    item_length: whole(row["item_length"], MAX_CLOCK),
    controls: controls(row["controls"]),
    rates: rates(row["rates"]),
  };
}

const CONTROLS: ReadonlySet<string> = new Set([
  "play",
  "pause",
  "skip",
  "previous",
  "next",
  "rate",
]);

// The commands a session takes now. A server from before them sends none.
function controls(value: unknown): string[] {
  if (value === undefined || value === null) return [];
  if (!Array.isArray(value) || value.length > 8) throw new Error("invalid_response");
  return value.filter((name): name is string => typeof name === "string" && CONTROLS.has(name));
}

function rates(value: unknown): number[] {
  if (value === undefined || value === null) return [];
  if (!Array.isArray(value) || value.length > 40) throw new Error("invalid_response");
  return value.map((rate) => {
    if (typeof rate !== "number" || !Number.isFinite(rate) || rate <= 0 || rate > 8)
      throw new Error("invalid_response");
    return rate;
  });
}

export interface SessionClock {
  position: number; // whole seconds, now
  length: number; // whole seconds, or 0 when it is not known
}

/**
 * Where one of a session's clocks stands now: counted on from the baseline at the session's
 * rate while it plays, never past the clock's end and never back before the baseline.
 */
export function sessionClock(
  session: PlayerSession,
  scope: "part" | "item",
  now: number,
): SessionClock | null {
  const base = scope === "part" ? session.part_position : session.item_position;
  const length = scope === "part" ? session.part_length : session.item_length;
  if (base === null) return null;
  const since = session.paused ? 0 : Math.max(0, now - session.observed_at);
  const at = base + since * session.rate;
  return {
    position: Math.floor((length > 0 ? Math.min(at, length) : at) / 1000),
    length: Math.floor(length / 1000),
  };
}

/** The speed as a parent reads it: "1.25", never "1.2500000001". */
export function sessionRate(session: PlayerSession): string {
  return String(Math.round(session.rate * 100) / 100);
}
