import { validCardID } from "./card-id";
import { record } from "./api";
import type { ContentIndex, ContentTitle, LibraryCard } from "./api/types.gen";
import { matchesSearch, searchTerms } from "./library";

function count(value: unknown, max = 10000): number {
  if (typeof value !== "number" || !Number.isSafeInteger(value) || value < 0 || value > max)
    throw new Error("invalid_response");
  return value;
}
export function decodeContents(value: unknown): ContentIndex {
  const row = record(value);
  if (
    !Array.isArray(row["titles"]) ||
    row["titles"].length > 50000 ||
    typeof row["truncated"] !== "boolean"
  )
    throw new Error("invalid_response");
  let bytes = 0;
  const titles = row["titles"].map((entry: unknown): ContentTitle => {
    const item = record(entry),
      id = item["card_id"],
      title = item["title"];
    if (
      typeof id !== "string" ||
      !validCardID(id) ||
      typeof title !== "string" ||
      !title.trim() ||
      title.length > 512
    )
      throw new Error("invalid_response");
    bytes += new TextEncoder().encode(title).length;
    const chapter = count(item["chapter"]),
      track = count(item["track"]);
    if (chapter < 1 || bytes > 8 * 1024 * 1024) throw new Error("invalid_response");
    return { card_id: id, chapter, track, title };
  });
  const indexed = count(row["indexed_cards"]),
    total = count(row["total_cards"]);
  if (indexed > total) throw new Error("invalid_response");
  return { titles, indexed_cards: indexed, total_cards: total, truncated: row["truncated"] };
}
export async function getContents(signal: AbortSignal): Promise<ContentIndex> {
  const response = await fetch("/api/v1/library/contents", {
    signal,
    credentials: "same-origin",
    cache: "no-store",
  });
  if (!response.ok) throw new Error("request_failed");
  const value: unknown = await response.json();
  return decodeContents(value);
}

export function contentMatches(
  cards: LibraryCard[],
  titles: ContentTitle[],
  query: string,
): Map<string, ContentTitle[]> {
  const terms = searchTerms(query);
  const result = new Map<string, ContentTitle[]>();
  if (!terms.length) return result;
  const members = new Map(
    cards.map((card) => {
      const metadata = [card.title, card.author, card.series, card.description].join(" ");
      return [card.id, terms.filter((term) => !matchesSearch(metadata, [term]))];
    }),
  );
  for (const entry of titles) {
    const missing = members.get(entry.card_id);
    if (
      missing === undefined ||
      !terms.some((term) => matchesSearch(entry.title, [term])) ||
      !matchesSearch(entry.title, missing)
    )
      continue;
    const matches = result.get(entry.card_id) ?? [];
    // Single-track chapters often repeat the track title; show one useful match.
    if (matches.some((item) => item.chapter === entry.chapter && item.title === entry.title))
      continue;
    if (matches.length < 3) matches.push(entry);
    result.set(entry.card_id, matches);
  }
  return result;
}
