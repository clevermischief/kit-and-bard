import { record, request } from "./api";
import type { Config, Report, Result } from "./api/types.gen";

function integer(value: unknown, min = 0, max = 8640000000000000): number {
  if (typeof value !== "number" || !Number.isSafeInteger(value) || value < min || value > max)
    throw new Error("invalid_response");
  return value;
}

function flag(value: unknown): boolean {
  if (typeof value !== "boolean") throw new Error("invalid_response");
  return value;
}

function host(value: unknown): string {
  if (typeof value !== "string" || value.length > 253 || !/^[a-z0-9.:-]+$/.test(value))
    throw new Error("invalid_response");
  return value;
}

function choice(value: unknown, choices: string[]): string {
  if (typeof value !== "string" || !choices.includes(value)) throw new Error("invalid_response");
  return value;
}

/** An address the server reports, or "" before it has seen one. */
function address(value: unknown): string {
  if (typeof value !== "string" || value.length > 45 || !/^[0-9a-f.:]*$/i.test(value))
    throw new Error("invalid_response");
  return value;
}

export const AWAY_CHOICES = ["home", "vpn"];

export function decodeReport(value: unknown): Report {
  const row = record(value);
  const c = record(row["config"]);
  if (
    !Array.isArray(c["resolvers"]) ||
    c["resolvers"].length < 1 ||
    c["resolvers"].length > 4 ||
    !Array.isArray(row["results"]) ||
    row["results"].length > 12
  )
    throw new Error("invalid_response");
  const config: Config = {
    enabled: flag(c["enabled"]),
    interval_minutes: integer(c["interval_minutes"], 5, 1440),
    resolvers: c["resolvers"].map(host),
    notices: flag(c["notices"]),
    quiet_start: integer(c["quiet_start"], 0, 23),
    quiet_end: integer(c["quiet_end"], 0, 23),
    away: choice(c["away"], AWAY_CHOICES),
  };
  const results: Result[] = row["results"].map((value: unknown) => {
    const r = record(value);
    return {
      kind: choice(r["kind"], [
        "broker",
        "api",
        "authentication",
        "artwork",
        "icons",
        "resolver",
        "web",
      ]),
      host: host(r["host"]),
      status: choice(r["status"], [
        "reachable",
        "dns_failed",
        "tcp_failed",
        "tls_failed",
        "http_failed",
        "resolver_failed",
        "blocked",
        "deferred",
      ]),
      checked_at: integer(r["checked_at"]),
      last_success_at: integer(r["last_success_at"]),
      latency_ms: integer(r["latency_ms"]),
    };
  });
  return {
    config,
    results,
    running: flag(row["running"]),
    next_check_at: integer(row["next_check_at"]),
    manual_after: integer(row["manual_after"]),
    notice: choice(row["notice"], [
      "",
      "dependency_unreachable",
      "resolver_unreachable",
      "recovered",
    ]),
    notice_at: integer(row["notice_at"]),
    address: address(row["address"]),
    address_changed_at: integer(row["address_changed_at"]),
  };
}

export async function getDiagnostics(): Promise<Report> {
  return decodeReport(await request("/api/v1/system/diagnostics"));
}
export async function checkDiagnostics(): Promise<Report> {
  return decodeReport(await request("/api/v1/system/diagnostics/check", {}));
}
export async function saveDiagnostics(config: Config): Promise<Report> {
  return decodeReport(await request("/api/v1/system/diagnostics/config", config, "PUT"));
}
/** Changes only the away-from-home wording; results stay. */
export async function saveAway(away: string): Promise<Report> {
  return decodeReport(await request("/api/v1/system/diagnostics/away", { away }, "PUT"));
}
