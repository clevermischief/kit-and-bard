import { m } from "./paraglide/messages.js";

export function savedHeadphoneLimit(value: unknown): boolean | null {
  return typeof value === "boolean" ? value : null;
}

export function headphoneLimitLabel(limited: boolean | null | undefined): string {
  if (limited == null) return m.hp_limit_unknown();
  return limited ? m.hp_limit_on() : m.hp_limit_off();
}
