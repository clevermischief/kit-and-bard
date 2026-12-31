// The command log: every command sent to a player, or refused for an API key, with
// where it came from. Read-only for the parent.
import { dashboardJSON, record } from "./api";
import type { CommandDetail, CommandEntry, CommandLogPage, CommandSource } from "./api/types.gen";

export const SOURCE_KINDS = ["key", "jukebox", "routine", "web", "system"] as const;

export class CommandLogError extends Error {}

function integer(value: unknown, min: number): number {
  if (typeof value !== "number" || !Number.isSafeInteger(value) || value < min)
    throw new Error("invalid_response");
  return value;
}

function text(value: unknown, max: number): string {
  if (typeof value !== "string" || [...value].length > max) throw new Error("invalid_response");
  return value;
}

function optionalText(value: unknown, max: number): string | undefined {
  return value === undefined ? undefined : text(value, max);
}
function optionalInteger(value: unknown): number | undefined {
  return value === undefined ? undefined : integer(value, 0);
}

function decodeDetail(value: unknown): CommandDetail {
  const row = record(value),
    out: CommandDetail = {};
  const card = optionalText(row["card_id"], 32),
    chapter = optionalText(row["chapter_key"], 128),
    host = optionalText(row["stream_host"], 253),
    setting = optionalText(row["setting"], 32);
  const level = optionalInteger(row["level"]),
    seconds = optionalInteger(row["seconds"]);
  if (card !== undefined) out.card_id = card;
  if (chapter !== undefined) out.chapter_key = chapter;
  if (host !== undefined) out.stream_host = host;
  if (setting !== undefined) out.setting = setting;
  if (level !== undefined) out.level = level;
  if (seconds !== undefined) out.seconds = seconds;
  return out;
}

function decodeSource(value: unknown): CommandSource {
  const row = record(value),
    kind = text(row["kind"], 16);
  if (!(SOURCE_KINDS as readonly string[]).includes(kind)) throw new Error("invalid_response");
  return {
    kind,
    id: integer(row["id"], 0),
    name: text(row["name"], 80),
    via: text(row["via"], 40),
    client_ip: text(row["client_ip"], 45),
  };
}

export function decodeEntry(value: unknown): CommandEntry {
  const row = record(value);
  return {
    id: integer(row["id"], 1),
    at: integer(row["at"], 0),
    player_id: text(row["player_id"], 128),
    player_name: text(row["player_name"], 80),
    action: text(row["action"], 32),
    detail: decodeDetail(row["detail"]),
    source: decodeSource(row["source"]),
    result: text(row["result"], 64),
  };
}

export function decodePage(value: unknown): CommandLogPage {
  const row = record(value),
    entries = row["entries"];
  if (!Array.isArray(entries) || entries.length > 100) throw new Error("invalid_response");
  return { entries: entries.map(decodeEntry), before: integer(row["before"], 0) };
}

export type CommandFilter = { player?: string; kind?: string; source?: number; before?: number };

const call = dashboardJSON((code) => new CommandLogError(code));

export async function getCommands(
  filter: CommandFilter = {},
  signal?: AbortSignal,
): Promise<CommandLogPage> {
  const query = new URLSearchParams();
  if (filter.player) query.set("player", filter.player);
  if (filter.kind) query.set("kind", filter.kind);
  if (filter.source) query.set("source", String(filter.source));
  if (filter.before) query.set("before", String(filter.before));
  const suffix = query.size ? "?" + query.toString() : "";
  return decodePage(await call("/api/v1/commands" + suffix, "GET", undefined, signal));
}
