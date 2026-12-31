// One way to show times of day and dates across the app, in the browser's locale, so a
// routine's "19:30" reads the same as Activity's and the player tile's times.
export function regionalLocale(): string {
  return globalThis.navigator?.languages?.[0] ?? Intl.DateTimeFormat().resolvedOptions().locale;
}

export function dateTime(
  options: Intl.DateTimeFormatOptions,
  locale = regionalLocale(),
): Intl.DateTimeFormat {
  return new Intl.DateTimeFormat(locale, options);
}

const clock = (locale: string) => dateTime({ timeStyle: "short" }, locale);

/** A wall-clock "HH:MM" as the locale writes a time of day; anything else is returned as given. */
export function clockTime(value: string, locale: string = regionalLocale()): string {
  const match = /^(\d{1,2}):(\d{2})$/.exec(value);
  if (!match) return value;
  const hours = Number(match[1]),
    minutes = Number(match[2]);
  if (hours > 23 || minutes > 59) return value;
  return clock(locale).format(new Date(2000, 0, 1, hours, minutes));
}

/** A moment in epoch milliseconds: the time alone when it falls on today, otherwise with the date. */
export function momentText(ms: number, now: number, locale: string = regionalLocale()): string {
  const at = new Date(ms);
  const today = at.toDateString() === new Date(now).toDateString();
  return dateTime(
    today ? { timeStyle: "short" } : { dateStyle: "medium", timeStyle: "short" },
    locale,
  ).format(at);
}
