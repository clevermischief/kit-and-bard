// A key's expiry as the value of a datetime-local field, in the device's own time.

function pad(value: number): string {
  return String(value).padStart(2, "0");
}

/** Unix milliseconds as "YYYY-MM-DDTHH:MM" in local time; 0 (never) is empty. */
export function toLocalInput(millis: number): string {
  if (!millis) return "";
  const d = new Date(millis);
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

/** The field's value as Unix milliseconds: empty is 0 (never), anything unreadable null. */
export function fromLocalInput(value: string): number | null {
  if (value.trim() === "") return 0;
  if (!/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}$/.test(value)) return null;
  const millis = new Date(value).getTime();
  return Number.isFinite(millis) && millis > 0 ? millis : null;
}
