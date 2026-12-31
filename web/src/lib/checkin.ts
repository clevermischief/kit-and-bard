import { request } from "./api";
import type { CheckinStatus } from "./api/types.gen";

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

export function decodeCheckinStatus(value: Record<string, unknown>): CheckinStatus {
  return {
    enabled: flag(value, "enabled"),
    endpoint_configured: flag(value, "endpoint_configured"),
    last_sent_at: int(value, "last_sent_at"),
    last_status: text(value, "last_status"),
    last_payload_json: text(value, "last_payload_json"),
    preview_json: text(value, "preview_json"),
    worker_url: text(value, "worker_url"),
  };
}

export async function getCheckinStatus(signal?: AbortSignal): Promise<CheckinStatus> {
  const value = await request("/api/v1/system/checkin", undefined, "GET", signal);
  return decodeCheckinStatus(value);
}

export async function saveCheckinEnabled(
  enabled: boolean,
  signal?: AbortSignal,
): Promise<CheckinStatus> {
  const value = await request("/api/v1/system/checkin", { enabled }, "PUT", signal);
  return decodeCheckinStatus(value);
}

export function formatCheckinTime(unixSeconds: number): string {
  if (!Number.isFinite(unixSeconds) || unixSeconds <= 0) return "";
  try {
    return new Intl.DateTimeFormat(undefined, {
      dateStyle: "medium",
      timeStyle: "short",
    }).format(new Date(unixSeconds * 1000));
  } catch {
    return new Date(unixSeconds * 1000).toISOString();
  }
}
