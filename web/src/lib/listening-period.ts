// Civil dates and the periods Stats and In review step through. A date here is a household
// day as "YYYY-MM-DD"; no timezone takes part, so a clock change cannot move one.
import { m } from "./paraglide/messages.js";
import { dateTime, regionalLocale } from "./time-format";

export interface Period {
  first: string;
  last: string;
}
export type Span = "days7" | "days30" | "month" | "year" | "custom";

const DAY = 86400000;
const parse = (day: string) => Date.parse(`${day}T00:00:00Z`);
const write = (ms: number) => new Date(ms).toISOString().slice(0, 10);

export function addDays(day: string, days: number): string {
  return write(parse(day) + days * DAY);
}
export function daysIn(period: Period): number {
  return Math.round((parse(period.last) - parse(period.first)) / DAY) + 1;
}
/** Monday is 0. */
export function weekday(day: string): number {
  return (new Date(parse(day)).getUTCDay() + 6) % 7;
}

function monthOf(day: string, move: number): Period {
  const year = Number(day.slice(0, 4)),
    month = Number(day.slice(5, 7)) - 1 + move;
  return { first: write(Date.UTC(year, month, 1)), last: write(Date.UTC(year, month + 1, 0)) };
}

function yearOf(day: string, move: number): Period {
  const year = Number(day.slice(0, 4)) + move;
  return { first: `${year}-01-01`, last: `${year}-12-31` };
}

/** The period of this span that holds a day; the rolling ones end on it. */
export function periodOf(span: Span, day: string): Period {
  if (span === "month") return monthOf(day, 0);
  if (span === "year") return yearOf(day, 0);
  return { first: addDays(day, span === "days30" ? -29 : -6), last: day };
}

/** The period before (-1) or after (1). */
export function stepPeriod(span: Span, period: Period, move: -1 | 1): Period {
  if (span === "month") return monthOf(period.first, move);
  if (span === "year") return yearOf(period.first, move);
  const days = daysIn(period) * move;
  return { first: addDays(period.first, days), last: addDays(period.last, days) };
}

export function formatDay(
  day: string,
  options: Intl.DateTimeFormatOptions,
  locale = regionalLocale(),
): string {
  return dateTime({ ...options, timeZone: "UTC" }, locale).format(parse(day));
}

export function formatRange(
  period: Period,
  options: Intl.DateTimeFormatOptions = { day: "numeric", month: "short", year: "numeric" },
  locale = regionalLocale(),
): string {
  return dateTime({ ...options, timeZone: "UTC" }, locale).formatRange(
    parse(period.first),
    parse(period.last),
  );
}

/** "December 2026", "2026" or the dates. */
export function periodTitle(span: Span, period: Period): string {
  if (span === "month") return formatDay(period.first, { month: "long", year: "numeric" });
  if (span === "year") return formatDay(period.first, { year: "numeric" });
  return formatRange(period);
}

/** Days as columns of weeks, Monday first, padded with "" to whole weeks. */
export function weekColumns(period: Period): string[][] {
  const cells: string[] = Array.from({ length: weekday(period.first) }, () => "");
  for (let day = period.first; day <= period.last; day = addDays(day, 1)) cells.push(day);
  while (cells.length % 7) cells.push("");
  return Array.from({ length: cells.length / 7 }, (_, i) => cells.slice(i * 7, i * 7 + 7));
}

/** Shades 1 to 4 by quartile of the days with listening, so one long day cannot pale the rest. */
export function shader(values: readonly number[]): (ms: number) => 0 | 1 | 2 | 3 | 4 {
  const sorted = values.filter((ms) => ms > 0).sort((a, b) => a - b);
  const at = (part: number) => sorted[Math.floor((sorted.length - 1) * part)] ?? 0;
  const [q1, q2, q3] = [at(0.25), at(0.5), at(0.75)] as const;
  return (ms) => (ms <= 0 ? 0 : ms <= q1 ? 1 : ms <= q2 ? 2 : ms <= q3 ? 3 : 4);
}

/** Daily values added up by month, in order, each with the first of its days. */
export function monthTotals(
  days: readonly { day: string; milliseconds: number }[],
): { day: string; milliseconds: number }[] {
  const months = new Map<string, { day: string; milliseconds: number }>();
  for (const { day, milliseconds } of days) {
    const month = months.get(day.slice(0, 7));
    if (month) month.milliseconds += milliseconds;
    else months.set(day.slice(0, 7), { day, milliseconds });
  }
  return [...months.values()];
}

export type TimeUnit = "minutes" | "hours" | "days";
export interface TimePart {
  value: string;
  unit: string;
}

/** Whole minutes, as minutes, hours and minutes, or days, hours and minutes. */
export function timeParts(
  ms: number,
  unit: TimeUnit = "hours",
  locale = regionalLocale(),
): TimePart[] {
  const minutes = Math.round(ms / 60000),
    number = new Intl.NumberFormat(locale);
  const part = (value: number, name: string) => ({ value: number.format(value), unit: name });
  if (unit === "minutes" || (unit === "hours" && minutes < 60))
    return [part(minutes, m.listening_unit_minutes())];
  const hours = Math.floor(minutes / 60),
    rest = minutes % 60 ? [part(minutes % 60, m.listening_unit_minutes())] : [];
  if (unit === "hours") return [part(hours, m.listening_unit_hours()), ...rest];
  return [
    part(Math.floor(hours / 24), m.listening_unit_days()),
    part(hours % 24, m.listening_unit_hours()),
    ...rest,
  ];
}

/** "8 h 18 min" */
export function timeText(ms: number, unit: TimeUnit = "hours", locale = regionalLocale()): string {
  return timeParts(ms, unit, locale)
    .map((part) => `${part.value} ${part.unit}`)
    .join(" ");
}

/** English needs one other form; a language with more gets Paraglide variants later. */
export function plural(count: number, one: () => string, other: () => string): string {
  return count === 1 ? one() : other();
}
