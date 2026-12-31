import { dashboardJSON, record } from "./api";
import type { HealthReport, Verdict } from "./api/types.gen";

function choice(value: unknown, choices: readonly string[]): string {
  if (typeof value !== "string" || !choices.includes(value)) throw new Error("invalid_response");
  return value;
}

function time(value: unknown): number {
  if (typeof value !== "number" || !Number.isSafeInteger(value) || value < 0)
    throw new Error("invalid_response");
  return value;
}

function resolver(value: unknown): string {
  if (
    typeof value !== "string" ||
    value.length < 2 ||
    value.length > 45 ||
    !/^[0-9a-f.:]+$/i.test(value)
  )
    throw new Error("invalid_response");
  return value;
}

const STATES = ["ok", "checking", "problem"] as const;
const CAUSES = [
  "",
  "internet_down",
  "yoto_unreachable",
  "sign_in",
  "live_link_down",
  "unconfirmed",
] as const;

/** Decodes the server track of the connection notices. */
export function decodeHealth(value: unknown): HealthReport {
  const row = record(value);
  const v = record(row["verdict"]);
  const resolvers = row["resolvers"];
  if (!Array.isArray(resolvers) || resolvers.length < 1 || resolvers.length > 4)
    throw new Error("invalid_response");
  const verdict: Verdict = {
    state: choice(v["state"], STATES),
    cause: choice(v["cause"], CAUSES),
    detail: choice(v["detail"], ["", "dns"]),
    grant: choice(v["grant"], ["", "players", "studio"]),
    since: time(v["since"]),
    checked_at: time(v["checked_at"]),
  };
  return {
    verdict,
    resolvers: resolvers.map(resolver),
    away: choice(row["away"], ["home", "vpn"]),
  };
}

const healthRequest = dashboardJSON(
  (code) => new Error(code === "sign_in_required" ? code : "request_failed"),
);

export async function getHealth(): Promise<HealthReport> {
  return decodeHealth(await healthRequest("/api/v1/system/health", "GET"));
}
