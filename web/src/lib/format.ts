import { dateTime, regionalLocale } from "./time-format";
// Locale-aware formatting through Intl. The locale decides 12h or 24h.

export interface Formatters {
  /** Clock time, e.g. "7:30 PM" or "19:30". */
  time(d: Date): string;
  /** Track position or length: "4:05", "1:02:03". */
  duration(totalSeconds: number): string;
  /** Battery and similar: "82%". Takes 0-100. */
  percent(value: number): string;
  number(value: number): string;
}

export function createFormatters(locale: string = regionalLocale(), timeZone?: string): Formatters {
  const time = dateTime(
    {
      hour: "numeric",
      minute: "2-digit",
      ...(timeZone === undefined ? {} : { timeZone }),
    },
    locale,
  );
  const pct = new Intl.NumberFormat(locale, { style: "percent", maximumFractionDigits: 0 });
  const num = new Intl.NumberFormat(locale);
  return {
    time: (d) => time.format(d),
    duration: (seconds) => durationText(seconds, "runtime", locale),
    percent: (value) => pct.format(value / 100),
    number: (value) => num.format(value),
  };
}

let digits: { locale: string; one: Intl.NumberFormat; two: Intl.NumberFormat } | undefined;

export function durationText(
  value: number,
  style: "seek" | "runtime" | "inspector" | "media",
  locale = regionalLocale(),
): string {
  const seconds = Math.max(0, style === "media" ? Math.round(value) : Math.floor(value));
  const hours = Math.floor(seconds / 3600),
    minutes = Math.floor(seconds / 60);
  const parts =
    style === "seek" || !hours ? [minutes, seconds % 60] : [hours, minutes % 60, seconds % 60];
  if (digits?.locale !== locale) {
    digits = {
      locale,
      one: new Intl.NumberFormat(locale, { useGrouping: false }),
      two: new Intl.NumberFormat(locale, { useGrouping: false, minimumIntegerDigits: 2 }),
    };
  }
  const { one, two } = digits;
  return parts
    .map((part, index) => (index > 0 || (style === "inspector" && !hours) ? two : one).format(part))
    .join(":");
}
