// What a player tile says about day and night mode. The mode is what the player last
// reported; the limit in force is its own report when fresh, otherwise the saved limit for that
// mode. The switch time is the player's own clock, as the official app shows it.
import type { PlayerView } from "./api/types.gen";

export interface DayNightState {
  mode: "day" | "night";
  /** The loudest step the player allows now, or null when unknown. */
  max: number | null;
  /** When the other mode starts, "HH:MM" on the player's clock, or null when unknown. */
  nextAt: string | null;
  /** The other mode's limit, or null when unknown. */
  nextMax: number | null;
}

/** What the day and night helpers read of a player; the jukebox page has the same fields. */
export type DayNightFacts = Pick<
  PlayerView,
  "connection" | "volume_max" | "day_mode" | "day_night"
>;

export function activeVolumeMax(player: DayNightFacts): number | null {
  if (player.connection !== "online") return null;
  if (player.volume_max !== null) return player.volume_max;
  if (player.day_mode === null || player.day_night === null) return null;
  return player.day_mode ? player.day_night.day_max : player.day_night.night_max;
}

export function dayNightState(player: DayNightFacts): DayNightState | null {
  if (player.connection !== "online" || player.day_mode === null) return null;
  const day = player.day_mode;
  const s = player.day_night;
  return {
    mode: day ? "day" : "night",
    max: activeVolumeMax(player),
    nextAt: s === null ? null : day ? s.night_starts : s.day_starts,
    nextMax: s === null ? null : day ? s.night_max : s.day_max,
  };
}

/** Whether a volume level is above what the player allows now. */
export function aboveLimit(level: number, state: DayNightState | null): boolean {
  return state !== null && state.max !== null && level > state.max;
}

function step(value: unknown): number | null {
  if (value === undefined || value === null) return null;
  if (typeof value !== "number" || !Number.isInteger(value) || value < 0 || value > 16)
    throw new Error("invalid_response");
  return value;
}

function clock(value: unknown): string | null {
  if (value === undefined || value === null) return null;
  if (typeof value !== "string" || !/^([01]\d|2[0-3]):[0-5]\d$/.test(value))
    throw new Error("invalid_response");
  return value;
}

/** Decodes the day and night fields of one player row; a server without them reads as unknown. */
export function decodeDayNight(
  row: Record<string, unknown>,
  online: boolean,
): Pick<PlayerView, "volume_max" | "day_mode" | "day_night"> {
  const max = step(row["volume_max"]);
  const mode = row["day_mode"] ?? null;
  if (mode !== null && typeof mode !== "boolean") throw new Error("invalid_response");
  if (!online && (max !== null || mode !== null)) throw new Error("invalid_response");
  const raw = row["day_night"] ?? null;
  if (raw === null) return { volume_max: max, day_mode: mode, day_night: null };
  if (typeof raw !== "object" || Array.isArray(raw)) throw new Error("invalid_response");
  const s = raw as Record<string, unknown>;
  return {
    volume_max: max,
    day_mode: mode,
    day_night: {
      day_max: step(s["day_max"]),
      night_max: step(s["night_max"]),
      day_starts: clock(s["day_starts"]),
      night_starts: clock(s["night_starts"]),
    },
  };
}
