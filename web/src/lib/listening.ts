// The figures of Stats and In review, checked as they arrive.
import { dashboardJSON, record } from "./api";
import type {
  ListeningCard,
  ListeningChapter,
  ListeningDay,
  ListeningPlayer,
  ListeningReport,
  ListeningSettingsChange,
  ListeningSettingsView,
  ListeningSpan,
} from "./api/types.gen";

export class ListeningError extends Error {}
export type ListeningKind = "week" | "month" | "year";
export interface ListeningQuery {
  first: string;
  last: string;
  kind: string;
  player: string;
  listener: number;
}

type Row = Record<string, unknown>;
const fail = (): never => {
  throw new Error("invalid_response");
};

function count(row: Row, key: string): number {
  const value = row[key];
  return typeof value === "number" && Number.isSafeInteger(value) && value >= 0 ? value : fail();
}

function text(row: Row, key: string): string {
  const value = row[key];
  return typeof value === "string" && value.length <= 2048 ? value : fail();
}

function flag(row: Row, key: string): boolean {
  const value = row[key];
  return typeof value === "boolean" ? value : fail();
}

function day(row: Row, key: string): string {
  const value = text(row, key);
  return /^\d{4}-\d{2}-\d{2}$/.test(value) ? value : fail();
}

function list<T>(row: Row, key: string, decode: (row: Row) => T, maximum = 20000): T[] {
  const value = row[key];
  if (!Array.isArray(value) || value.length > maximum) return fail();
  return value.map((item) => decode(record(item)));
}

function maybe<T>(row: Row, key: string, decode: (row: Row) => T): T | null {
  return row[key] === null ? null : decode(record(row[key]));
}

const decodeDay = (row: Row): ListeningDay => ({
  day: day(row, "day"),
  milliseconds: count(row, "milliseconds"),
  cards: count(row, "cards"),
  card_id: text(row, "card_id"),
});
const decodeSpan = (row: Row): ListeningSpan => ({
  first: day(row, "first"),
  last: day(row, "last"),
  milliseconds: count(row, "milliseconds"),
  cards: count(row, "cards"),
  sessions: count(row, "sessions"),
  finished: count(row, "finished"),
});
const decodeCard = (row: Row): ListeningCard => ({
  card_id: text(row, "card_id"),
  title: text(row, "title"),
  milliseconds: count(row, "milliseconds"),
  days: count(row, "days"),
  finishes: count(row, "finishes"),
  reached: count(row, "reached"),
  chapters: count(row, "chapters"),
  first_play: flag(row, "first_play"),
  weeks_running: count(row, "weeks_running"),
  hidden: flag(row, "hidden"),
});
const decodeChapter = (row: Row): ListeningChapter => ({
  card_id: text(row, "card_id"),
  key: text(row, "key"),
  title: text(row, "title"),
  plays: count(row, "plays"),
});
const decodePlayer = (row: Row): ListeningPlayer => ({
  player_id: text(row, "player_id"),
  name: text(row, "name"),
  milliseconds: count(row, "milliseconds"),
  card_id: text(row, "card_id"),
});

export function decodeListeningReport(value: unknown): ListeningReport {
  const row = record(value),
    hours = row["hours"];
  if (
    !Array.isArray(hours) ||
    hours.length !== 24 ||
    !hours.every((ms) => typeof ms === "number" && ms >= 0)
  )
    return fail();
  return {
    timezone: text(row, "timezone"),
    today: day(row, "today"),
    first: day(row, "first"),
    last: day(row, "last"),
    running: flag(row, "running"),
    tracked_from: row["tracked_from"] === "" ? "" : day(row, "tracked_from"),
    milliseconds: count(row, "milliseconds"),
    days_counted: count(row, "days_counted"),
    days_listened: count(row, "days_listened"),
    average_ms: count(row, "average_ms"),
    days_in_a_row: count(row, "days_in_a_row"),
    row_running: flag(row, "row_running"),
    chapters: count(row, "chapters"),
    cards: count(row, "cards"),
    sessions: count(row, "sessions"),
    finished: count(row, "finished"),
    first_plays: flag(row, "first_plays"),
    rows_covered: flag(row, "rows_covered"),
    days: list(row, "days", decodeDay),
    top_day: maybe(row, "top_day", decodeDay),
    top_week: maybe(row, "top_week", decodeSpan),
    top_month: maybe(row, "top_month", decodeSpan),
    previous: maybe(row, "previous", decodeSpan),
    played: list(row, "played", decodeCard),
    hours: hours as number[],
    players: list(row, "players", decodePlayer),
    repeats: list(row, "repeats", decodeChapter),
    calendar: list(row, "calendar", decodeDay),
  };
}

function cardNames(row: Row, key: string): string[] {
  const value = row[key];
  return Array.isArray(value) &&
    value.length <= 50 &&
    value.every((item) => typeof item === "string")
    ? value
    : fail();
}

export function decodeListeningSettings(value: unknown): ListeningSettingsView {
  const row = record(value),
    settings = record(row["settings"]);
  return {
    settings: {
      totals_days: count(settings, "totals_days"),
      week: cardNames(settings, "week"),
      month: cardNames(settings, "month"),
      year: cardNames(settings, "year"),
    },
    history_days: count(row, "history_days"),
    default_days: count(row, "default_days"),
  };
}

const call = dashboardJSON((code) => new ListeningError(code));

/** Without first and last the server answers with the seven days to its own today. */
export async function getListeningReport(
  query: Partial<ListeningQuery>,
  signal?: AbortSignal,
): Promise<ListeningReport> {
  const params = new URLSearchParams();
  if (query.first && query.last) {
    params.set("first_day", query.first);
    params.set("last_day", query.last);
  }
  if (query.kind) params.set("kind", query.kind);
  if (query.player) params.set("player", query.player);
  if (query.listener) params.set("listener", String(query.listener));
  return decodeListeningReport(
    await call(`/api/v1/listening/report?${params.toString()}`, "GET", undefined, signal),
  );
}

export async function getListeningSettings(): Promise<ListeningSettingsView> {
  return decodeListeningSettings(await call("/api/v1/listening/settings", "GET"));
}

async function put(change: Partial<ListeningSettingsChange>): Promise<ListeningSettingsView> {
  const body: ListeningSettingsChange = {
    totals_days: 0,
    expected_days: 0,
    confirm_shortening: false,
    kind: "",
    cards: [],
    ...change,
  };
  return decodeListeningSettings(await call("/api/v1/listening/settings", "PUT", body));
}

export function saveTotalsDays(
  days: number,
  expected: number,
  confirm: boolean,
): Promise<ListeningSettingsView> {
  return put({ totals_days: days, expected_days: expected, confirm_shortening: confirm });
}

/** The pictures one kind of review shows, in order; an empty list means the usual ones. */
export function saveReviewCards(
  kind: ListeningKind,
  cards: string[],
): Promise<ListeningSettingsView> {
  return put({ kind, cards });
}
