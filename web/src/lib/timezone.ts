// The household timezone (Settings): routine schedules, battery reminders and quiet hours
// follow it. "" follows the server's own timezone.
import { record, request } from "./api";
import type { Choice } from "./api/types.gen";

const NAME = /^[A-Za-z0-9_+-]+(\/[A-Za-z0-9_+-]+)*$/;

function zoneName(value: unknown, empty: boolean): string {
  if (typeof value !== "string" || value.length > 64 || (value === "" ? !empty : !NAME.test(value)))
    throw new Error("invalid_response");
  return value;
}

export function decodeTimezone(value: unknown): Choice {
  const row = record(value);
  const set = row["server_set"];
  if (typeof set !== "boolean") throw new Error("invalid_response");
  return {
    timezone: zoneName(row["timezone"], true),
    server: zoneName(row["server"], false),
    server_set: set,
  };
}

export async function getTimezone(): Promise<Choice> {
  return decodeTimezone(await request("/api/v1/settings/timezone"));
}

export async function saveTimezone(timezone: string): Promise<Choice> {
  return decodeTimezone(await request("/api/v1/settings/timezone", { timezone }, "PUT"));
}

/** Every IANA name this browser knows, for the picker. */
export function timezoneNames(): string[] {
  return Intl.supportedValuesOf("timeZone");
}

export function deviceTimezone(): string {
  return Intl.DateTimeFormat().resolvedOptions().timeZone;
}
