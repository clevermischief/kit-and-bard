import type { PlayerPauseRequest, PlayerPauseResponse, PlayerView } from "./api/types.gen";
import { record } from "./api";
import { controlEnabled } from "./player-controls";

export type PauseStatus =
  | "sending"
  | "waiting"
  | "paused"
  | "changed"
  | "unavailable"
  | "skipped"
  | "unconfirmed"
  | "not_sent";
export interface PauseRow {
  id: string;
  revision: string;
  status: PauseStatus;
}

export function pauseEligible(player: PlayerView): boolean {
  return (
    controlEnabled(player, "pause") &&
    (player.card_presence === "physical" || player.card_presence === "remote")
  );
}

export function pauseRequest(players: PlayerView[]): PlayerPauseRequest {
  return {
    players: players.map((player) => ({
      id: player.id,
      control_revision: player.control_revision,
    })),
  };
}

export function beginPause(players: PlayerView[]): PauseRow[] {
  return players.map((player) => ({
    id: player.id,
    revision: player.control_revision,
    status: pauseEligible(player) ? "sending" : "skipped",
  }));
}

export function observePauses(rows: PauseRow[], players: PlayerView[]): PauseRow[] {
  let changed = false;
  const next = rows.map((row) => {
    if (row.status !== "sending" && row.status !== "waiting" && row.status !== "unconfirmed")
      return row;
    const player = players.find((item) => item.id === row.id);
    if (
      !player ||
      player.connection !== "online" ||
      player.playback !== "paused" ||
      !player.control_revision ||
      player.control_revision === row.revision
    )
      return row;
    changed = true;
    return { ...row, status: "paused" as const };
  });
  return changed ? next : rows;
}

export function pauseReceipts(rows: PauseRow[], response: PlayerPauseResponse): PauseRow[] {
  return rows.map((row) => {
    if (row.status === "paused") return row;
    const result = response.players.find((item) => item.id === row.id);
    const status = result?.status === "sent" ? "waiting" : result?.status;
    if (
      status === "changed" ||
      status === "unavailable" ||
      status === "skipped" ||
      status === "not_sent" ||
      status === "waiting"
    )
      return { ...row, status };
    return { ...row, status: "unconfirmed" };
  });
}

export function finishPauses(rows: PauseRow[]): PauseRow[] {
  return rows.map((row) =>
    row.status === "sending" || row.status === "waiting" ? { ...row, status: "unconfirmed" } : row,
  );
}

function decodePauseResponse(value: unknown, request: PlayerPauseRequest): PlayerPauseResponse {
  const entries = record(value)["players"];
  if (!Array.isArray(entries) || entries.length !== request.players.length)
    throw new Error("invalid_response");
  const expected = new Set(request.players.map((player) => player.id));
  const players = entries.map((entry: unknown) => {
    const row = record(entry);
    const id = row["id"];
    const status = row["status"];
    if (
      typeof id !== "string" ||
      !expected.delete(id) ||
      typeof status !== "string" ||
      !["sent", "changed", "unavailable", "skipped", "unconfirmed", "not_sent"].includes(status)
    )
      throw new Error("invalid_response");
    return { id, status };
  });
  return { players };
}

export async function sendPauseAll(
  input: PlayerPauseRequest,
  signal: AbortSignal,
): Promise<PlayerPauseResponse> {
  const response = await fetch("/api/v1/players/pause-all", {
    method: "POST",
    credentials: "same-origin",
    cache: "no-store",
    signal,
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(input),
  });
  if (!response.ok) throw new Error("pause_unconfirmed");
  return decodePauseResponse(await response.json(), input);
}
