import { record, request } from "./api";
import type { RetentionPolicy } from "./api/types.gen";

function days(value: unknown): number {
  if (typeof value !== "number" || !Number.isInteger(value) || value < 1 || value > 3650)
    throw new Error("invalid_response");
  return value;
}

export function decodeRetention(value: unknown): RetentionPolicy {
  const row = record(value);
  const source = row["source"];
  if (source !== "settings" && source !== "fallback") throw new Error("invalid_response");
  const policy = { days: days(row["days"]), source, fallback_days: days(row["fallback_days"]) };
  if (source === "fallback" && policy.days !== policy.fallback_days)
    throw new Error("invalid_response");
  return policy;
}

export async function getRetention(): Promise<RetentionPolicy> {
  return decodeRetention(await request("/api/v1/history/retention"));
}

export async function saveRetention(
  expected: RetentionPolicy,
  value: number,
  confirm: boolean,
): Promise<RetentionPolicy> {
  return decodeRetention(
    await request(
      "/api/v1/history/retention",
      { days: value, expected, confirm_shortening: confirm },
      "PUT",
    ),
  );
}
