import { record, request } from "./api";
import type {
  DataDeletePreview,
  DataDeleteResult,
  DataSummary,
  DataSummaryItem,
  DataSummaryPlayer,
  DisconnectResult,
  ForgetPlayerPreview,
  ForgetPlayerResult,
  ResetDataResult,
} from "./api/types.gen";

export type DeleteDataKind = "history" | "battery" | "artwork";

function text(value: Record<string, unknown>, key: string): string {
  const field = value[key];
  if (typeof field !== "string") throw new Error("invalid_response");
  return field;
}

function flag(value: Record<string, unknown>, key: string): boolean {
  const field = value[key];
  if (typeof field !== "boolean") throw new Error("invalid_response");
  return field;
}

function int(value: Record<string, unknown>, key: string): number {
  const field = value[key];
  if (typeof field !== "number" || !Number.isSafeInteger(field)) {
    throw new Error("invalid_response");
  }
  return field;
}

function list<T>(
  value: Record<string, unknown>,
  key: string,
  parse: (row: Record<string, unknown>) => T,
): T[] {
  const field = value[key];
  if (!Array.isArray(field)) throw new Error("invalid_response");
  return field.map((entry: unknown) => parse(record(entry)));
}

function stringList(value: Record<string, unknown>, key: string): string[] {
  const field = value[key];
  if (!Array.isArray(field)) throw new Error("invalid_response");
  return field.map((entry: unknown) => {
    if (typeof entry !== "string") throw new Error("invalid_response");
    return entry;
  });
}

export async function getDataSummary(signal?: AbortSignal): Promise<DataSummary> {
  const value = await request("/api/v1/data/summary", undefined, "GET", signal);
  return {
    modules: stringList(value, "modules"),
    history_retention_days: int(value, "history_retention_days"),
    battery_retention_days: int(value, "battery_retention_days"),
    battery_enabled: flag(value, "battery_enabled"),
    studio_media_enabled: flag(value, "studio_media_enabled"),
    items: list<DataSummaryItem>(value, "items", (row) => ({
      kind: text(row, "kind"),
      count: int(row, "count"),
      oldest_at: int(row, "oldest_at"),
      bytes: int(row, "bytes"),
      retention_days: int(row, "retention_days"),
    })),
    players: list<DataSummaryPlayer>(value, "players", (row) => ({
      id: text(row, "id"),
      name: text(row, "name"),
      model: text(row, "model"),
      history_count: int(row, "history_count"),
      battery_count: int(row, "battery_count"),
      bookmark_count: int(row, "bookmark_count"),
      snapshot_count: int(row, "snapshot_count"),
    })),
  };
}

export async function previewDeleteData(
  kind: DeleteDataKind,
  playerId: string,
): Promise<DataDeletePreview> {
  const value = await request("/api/v1/data/delete/preview", { kind, player_id: playerId });
  return {
    kind: text(value, "kind"),
    player_id: text(value, "player_id"),
    player_name: text(value, "player_name"),
    count: int(value, "count"),
    oldest_at: int(value, "oldest_at"),
    bytes: int(value, "bytes"),
    token: text(value, "token"),
  };
}

export async function applyDeleteData(token: string): Promise<DataDeleteResult> {
  const value = await request("/api/v1/data/delete", { token });
  return {
    ok: flag(value, "ok"),
    kind: text(value, "kind"),
    player_id: text(value, "player_id"),
    deleted: int(value, "deleted"),
    bytes: int(value, "bytes"),
  };
}

export async function previewForgetPlayer(playerId: string): Promise<ForgetPlayerPreview> {
  const value = await request("/api/v1/data/forget-player/preview", { player_id: playerId });
  return {
    player_id: text(value, "player_id"),
    name: text(value, "name"),
    model: text(value, "model"),
    history_count: int(value, "history_count"),
    battery_count: int(value, "battery_count"),
    bookmark_count: int(value, "bookmark_count"),
    snapshot_count: int(value, "snapshot_count"),
    listener_links: int(value, "listener_links"),
    routine_links: int(value, "routine_links"),
    api_key_links: int(value, "api_key_links"),
    token: text(value, "token"),
  };
}

export async function applyForgetPlayer(token: string): Promise<ForgetPlayerResult> {
  const value = await request("/api/v1/data/forget-player", { token });
  return {
    ok: flag(value, "ok"),
    player_id: text(value, "player_id"),
    name: text(value, "name"),
    removed_snapshots: int(value, "removed_snapshots"),
  };
}

export async function disconnectAccount(app: "players" | "studio"): Promise<DisconnectResult> {
  const value = await request("/api/v1/yoto/disconnect", { app });
  return {
    ok: flag(value, "ok"),
    app: text(value, "app"),
    upstream_revoked: flag(value, "upstream_revoked"),
  };
}

export async function resetHouseholdData(phrase: string): Promise<ResetDataResult> {
  const value = await request("/api/v1/data/reset", { phrase });
  return {
    ok: flag(value, "ok"),
    restarting: flag(value, "restarting"),
  };
}

export function resetPhraseMatches(input: string, expected: string): boolean {
  return expected.length > 0 && input === expected;
}

export function formatStorageBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return "0 B";
  const units = ["B", "KB", "MB", "GB"] as const;
  let value = bytes;
  let idx = 0;
  while (value >= 1024 && idx < units.length - 1) {
    value /= 1024;
    idx++;
  }
  return idx === 0
    ? `${Math.round(value)} B`
    : `${value.toFixed(value >= 10 ? 0 : 1)} ${units[idx]}`;
}

export function formatOldestDate(timestampMs: number, locale = "en-US"): string {
  if (!Number.isFinite(timestampMs) || timestampMs <= 0) return "";
  return new Intl.DateTimeFormat(locale, { dateStyle: "medium" }).format(new Date(timestampMs));
}
