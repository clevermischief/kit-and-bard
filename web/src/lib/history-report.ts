import { inspectableCard } from "./card-id";
import { record } from "./api";
import type { Summary, CardTotal, LibraryCard } from "./api/types.gen";

function milliseconds(value: unknown): number {
  if (typeof value !== "number" || !Number.isSafeInteger(value) || value < 0)
    throw new Error("invalid_response");
  return value;
}

function card(value: unknown): CardTotal {
  const row = record(value);
  if (
    typeof row["card_id"] !== "string" ||
    typeof row["card_title"] !== "string" ||
    row["card_title"].length > 2048 ||
    typeof row["inspectable"] !== "boolean"
  )
    throw new Error("invalid_response");
  const inspectable = inspectableCard(row["card_id"], row["inspectable"]);
  return {
    card_id: row["card_id"],
    card_title: row["card_title"],
    inspectable,
    milliseconds: milliseconds(row["milliseconds"]),
  };
}

export function decodeSummary(value: unknown): Summary {
  const row = record(value);
  if (
    !Array.isArray(row["days"]) ||
    row["days"].length > 3663 ||
    !Array.isArray(row["cards"]) ||
    row["cards"].length > 10
  )
    throw new Error("invalid_response");
  const days = row["days"].map((value) => {
    const day = record(value);
    if (typeof day["date"] !== "string" || !/^\d{4}-\d{2}-\d{2}$/.test(day["date"]))
      throw new Error("invalid_response");
    return { date: day["date"], milliseconds: milliseconds(day["milliseconds"]) };
  });
  const total = milliseconds(row["milliseconds"]);
  if (days.reduce((sum, day) => sum + day.milliseconds, 0) !== total)
    throw new Error("invalid_response");
  return {
    milliseconds: total,
    days,
    cards: row["cards"].map(card),
    sources: reportItems(row["sources"], 5, sourceTotal),
    play_sends: reportItems(row["play_sends"], 100000, playSend),
  };
}

function reportItems<T>(value: unknown, bound: number, decode: (item: unknown) => T): T[] {
  if (value === undefined) return [];
  if (!Array.isArray(value) || value.length > bound) throw new Error("invalid_response");
  return value.map(decode);
}

function sourceTotal(value: unknown): Summary["sources"][number] {
  const row = record(value);
  if (typeof row["source"] !== "string") throw new Error("invalid_response");
  return {
    source: row["source"],
    sessions: milliseconds(row["sessions"]),
    milliseconds: milliseconds(row["milliseconds"]),
  };
}

function playSend(value: unknown): Summary["play_sends"][number] {
  const row = record(value);
  const { player_id, player_name, card_id, card_title, matched } = row;
  if (
    typeof player_id !== "string" ||
    typeof player_name !== "string" ||
    typeof card_id !== "string" ||
    typeof card_title !== "string" ||
    typeof matched !== "boolean"
  )
    throw new Error("invalid_response");
  return {
    player_id,
    player_name,
    card_id,
    card_title,
    matched,
    sent_at: milliseconds(row["sent_at"]),
  };
}

export function reportQuery(query: string): string {
  const params = new URLSearchParams(query);
  params.delete("cursor");
  params.set("timezone", Intl.DateTimeFormat().resolvedOptions().timeZone);
  return params.toString();
}

async function reportResponse(path: string, query: string, signal: AbortSignal): Promise<Response> {
  const response = await fetch(`/api/v1/history/${path}?${reportQuery(query)}`, {
    signal,
    credentials: "same-origin",
    cache: "no-store",
  });
  if (response.status === 413) throw new Error("history_report_too_large");
  if (!response.ok) throw new Error("history_unavailable");
  return response;
}

export async function getSummary(query: string, signal: AbortSignal): Promise<Summary> {
  const response = await reportResponse("summary", query, signal);
  const value: unknown = await response.json();
  return decodeSummary(value);
}

export async function exportHistory(query: string, signal: AbortSignal): Promise<Blob> {
  const response = await reportResponse("export.csv", query, signal);
  if (!response.headers.get("Content-Type")?.startsWith("text/csv"))
    throw new Error("invalid_response");
  return response.blob();
}

export function reportCard(card: CardTotal): LibraryCard {
  return {
    id: card.card_id,
    title: card.card_title || card.card_id,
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
