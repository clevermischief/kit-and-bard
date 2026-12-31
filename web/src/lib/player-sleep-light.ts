import type { LightColor } from "./api/types.gen";

// Requested player colours, independent of the dashboard theme palette.
export const INITIAL_LIGHT_COLOR = "#ffb040";
export const OFF_LIGHT_COLOR = "#000000";

// Next occurrence in the adult's browser timezone, including calendar/DST changes.
export function secondsUntil(value: string, now: Date): number | null {
  if (!/^([01]\d|2[0-3]):[0-5]\d$/.test(value)) return null;
  const [hour, minute] = value.split(":").map(Number);
  if (hour === undefined || minute === undefined) return null;
  const start = now.getTime();
  // At most 720 minute boundaries. Match the actual clock, including repeated
  // autumn times; a skipped spring time has no occurrence and is rejected.
  for (let at = Math.floor(start / 60000) * 60000 + 60000; at <= start + 43200000; at += 60000) {
    const target = new Date(at);
    if (target.getHours() === hour && target.getMinutes() === minute)
      return Math.ceil((at - start) / 1000);
  }
  return null;
}

export function lightColor(value: string): LightColor | null {
  if (!/^#[a-fA-F0-9]{6}$/.test(value)) return null;
  return {
    r: parseInt(value.slice(1, 3), 16),
    g: parseInt(value.slice(3, 5), 16),
    b: parseInt(value.slice(5, 7), 16),
  };
}
