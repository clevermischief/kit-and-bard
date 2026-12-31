import { record } from "./api";
import type {
  PlayerPreference,
  PlayerPreferences,
  PlayerPreferencesRequest,
} from "./api/types.gen";
import { decodeShellColour } from "./player-colours";

export class PreferencesConflict extends Error {}

function decodePreference(value: unknown): PlayerPreference {
  const row = record(value);
  const id = row["id"];
  const name = row["name"];
  const alias = row["alias"];
  const hidden = row["hidden"];
  const history_paused = row["history_paused"];
  if (
    typeof id !== "string" ||
    !id ||
    id.length > 128 ||
    typeof name !== "string" ||
    name.length > 512 ||
    typeof alias !== "string" ||
    [...alias].length > 80 ||
    typeof hidden !== "boolean" ||
    typeof history_paused !== "boolean"
  )
    throw new Error("invalid_response");
  return {
    id,
    name,
    alias,
    hidden,
    history_paused,
    shell_colour: decodeShellColour(row["shell_colour"]),
  };
}

export function decodePreferences(value: unknown): PlayerPreferences {
  const row = record(value);
  const revision = row["revision"];
  const entries = row["players"];
  if (
    typeof revision !== "number" ||
    !Number.isSafeInteger(revision) ||
    revision < 0 ||
    !Array.isArray(entries) ||
    entries.length > 100
  ) {
    throw new Error("invalid_response");
  }
  const players = entries.map((entry: unknown) => decodePreference(entry));
  if (new Set(players.map((player) => player.id)).size !== players.length)
    throw new Error("invalid_response");
  return { revision, players };
}

export async function getPlayerPreferences(): Promise<PlayerPreferences> {
  return preferenceRequest();
}

export async function putPlayerPreferences(value: PlayerPreferences): Promise<PlayerPreferences> {
  const body: PlayerPreferencesRequest = {
    revision: value.revision,
    players: value.players.map(({ id, alias, hidden, shell_colour, history_paused }) => ({
      id,
      alias,
      hidden,
      shell_colour: decodeShellColour(shell_colour),
      history_paused,
    })),
  };
  return preferenceRequest(body);
}

async function preferenceRequest(body?: PlayerPreferencesRequest): Promise<PlayerPreferences> {
  const response = await fetch(
    "/api/v1/players/preferences",
    body === undefined
      ? {
          credentials: "same-origin",
          cache: "no-store",
        }
      : {
          method: "PUT",
          credentials: "same-origin",
          cache: "no-store",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(body),
        },
  );
  if (response.status === 409) throw new PreferencesConflict();
  if (!response.ok) throw new Error("request_failed");
  const value: unknown = await response.json();
  return decodePreferences(value);
}

// Return a replacement array so keyboard reordering works with Svelte runes.
export function movePreference(
  rows: PlayerPreference[],
  index: number,
  direction: number,
): PlayerPreference[] {
  const target = index + direction;
  if (index < 0 || index >= rows.length || target < 0 || target >= rows.length) return rows;
  const result = [...rows];
  const selected = result[index];
  const other = result[target];
  if (selected && other) {
    result[index] = other;
    result[target] = selected;
  }
  return result;
}
