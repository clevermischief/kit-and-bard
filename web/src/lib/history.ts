import { inspectableCard } from "./card-id";
import { record } from "./api";
import type { Entry, Page, LibraryCard } from "./api/types.gen";
import { libraryArtwork } from "./library";
import { playerLabel, safeArtwork } from "./player-presentation";

function text(row: Record<string, unknown>, key: string): string {
  const value = row[key];
  if (typeof value !== "string" || value.length > 2048) throw new Error("invalid_response");
  return value;
}

function timestamp(row: Record<string, unknown>, key: string): number {
  const value = row[key];
  if (
    typeof value !== "number" ||
    !Number.isSafeInteger(value) ||
    value <= 0 ||
    value > 253402300799999
  )
    throw new Error("invalid_response");
  return value;
}

export function decodeEntry(value: unknown): Entry {
  const row = record(value);
  const started_at = timestamp(row, "started_at"),
    ended_at = timestamp(row, "ended_at");
  if (ended_at < started_at || typeof row["inspectable"] !== "boolean")
    throw new Error("invalid_response");
  const card_id = text(row, "card_id");
  const inspectable = inspectableCard(card_id, row["inspectable"]);
  const evidence = playbackEvidence(row);
  return {
    ...evidence,
    id: text(row, "id"),
    player_id: text(row, "player_id"),
    player_name: text(row, "player_name"),
    card_id,
    card_title: text(row, "card_title"),
    chapter_key: text(row, "chapter_key"),
    track_key: text(row, "track_key"),
    chapter_title: text(row, "chapter_title"),
    track_title: text(row, "track_title"),
    started_at,
    ended_at,
    inspectable,
    // Display only: the card's cover, the item's icon and the label the player draws.
    cover_url: libraryArtwork(row["cover_url"] === undefined ? "" : text(row, "cover_url")),
    icon_url: safeArtwork(row["icon_url"]),
    chapter_label: playerLabel(row["chapter_label"]),
  };
}

function playbackEvidence(row: Record<string, unknown>): Partial<Entry> {
  const evidence: Partial<Entry> = {};
  if (row["stream_track"] !== undefined) {
    if (typeof row["stream_track"] !== "boolean") throw new Error("invalid_response");
    evidence.stream_track = row["stream_track"];
  }
  if (row["source"] !== undefined) evidence.source = text(row, "source");
  for (const key of [
    "source_started_at",
    "insertion_observed_at",
    "paused_at",
    "resumed_at",
  ] as const) {
    if (row[key] !== undefined) evidence[key] = timestamp(row, key);
  }
  return evidence;
}

export function activityQuery(from: string, to: string, player: string, search: string): string {
  const params = new URLSearchParams();
  params.set("first_day", from);
  params.set("last_day", to);
  if (player) params.set("player", player);
  if (search.trim()) params.set("search", search.trim());
  return params.toString();
}

// playedTitle is what a row says was playing. Many cards name a one-track chapter after its
// track, or one inside the other ("Moon" and "1. Moon"), so a repeat shows once, the longer.
export function playedTitle(chapter: string, track: string): string {
  const a = chapter.trim().toLowerCase(),
    b = track.trim().toLowerCase();
  if (!b || a.includes(b)) return chapter;
  if (!a || b.includes(a)) return track;
  return `${chapter} · ${track}`;
}

export function decodeHistory(value: unknown): Page {
  const page = record(value);
  if (!Array.isArray(page["entries"]) || page["entries"].length > 100)
    throw new Error("invalid_response");
  return { entries: page["entries"].map(decodeEntry), next: text(page, "next") };
}

// Local midnight through the following midnight respects DST and local dates.
export function historyQuery(
  from: string,
  to: string,
  player: string,
  cursor = "",
  search = "",
): string {
  const query = new URLSearchParams();
  if (from) query.set("from", new Date(`${from}T00:00:00`).toISOString());
  if (to) {
    const end = new Date(`${to}T00:00:00`);
    end.setDate(end.getDate() + 1);
    query.set("to", end.toISOString());
  }
  if (player) query.set("player", player);
  if (cursor) query.set("cursor", cursor);
  if (search.trim()) query.set("search", search.trim());
  return query.toString();
}

export async function getHistory(query: string, signal: AbortSignal): Promise<Page> {
  const response = await fetch(`/api/v1/history?${query}`, {
    signal,
    credentials: "same-origin",
    cache: "no-store",
  });
  if (!response.ok)
    throw new Error(response.status === 413 ? "history_report_too_large" : "history_unavailable");
  const value: unknown = await response.json();
  return decodeHistory(value);
}

export function historyPageQuery(query: string, cursor: string): string {
  const params = new URLSearchParams(query);
  if (cursor) params.set("cursor", cursor);
  return params.toString();
}

export function inspectorCard(entry: Entry): LibraryCard {
  return {
    id: entry.card_id,
    title: entry.card_title || entry.card_id,
    cover_url: "",
    author: "",
    series: "",
    description: "",
    kind: "other",
    duration: null,
    added_at: null,
    changed_at: null,
    played_at: null,
  };
}

export function localDate(date: Date): string {
  return `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, "0")}-${String(date.getDate()).padStart(2, "0")}`;
}

export type HistoryRange = "today" | "week" | "month";

/** The from/through dates (local, inclusive) for a quick range ending today. */
export function rangeDates(range: HistoryRange, now: Date): { from: string; to: string } {
  const start = new Date(now);
  start.setDate(now.getDate() - (range === "today" ? 0 : range === "week" ? 6 : 29));
  return { from: localDate(start), to: localDate(now) };
}

/** Entries grouped by the local day they started, keeping their order. */
export function groupByDay<T extends { started_at: number }>(
  entries: T[],
  dayOf = (entry: T) => localDate(new Date(entry.started_at)),
): { day: string; entries: T[] }[] {
  const groups: { day: string; entries: T[] }[] = [];
  for (const entry of entries) {
    const day = dayOf(entry);
    const last = groups.at(-1);
    if (last?.day === day) last.entries.push(entry);
    else groups.push({ day, entries: [entry] });
  }
  return groups;
}

/** "today", "yesterday" or "" for a local YYYY-MM-DD day. */
export function relativeDay(day: string, now: Date): "today" | "yesterday" | "" {
  if (day === localDate(now)) return "today";
  const yesterday = new Date(now);
  yesterday.setDate(now.getDate() - 1);
  return day === localDate(yesterday) ? "yesterday" : "";
}
