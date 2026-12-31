import { validCardID } from "./card-id";
import { record, request } from "./api";
import type {
  EmbargoPolicy,
  CardEmbargoChange,
  GiftRef,
  LibraryCard,
  LibraryView,
  QuarantineChange,
  QuarantinedCard,
  LibraryAddition,
} from "./api/types.gen";
import { isLocalArtwork, isPhotoURL } from "./artwork";
import {
  CARD_SORTS,
  orderCards,
  shelfPosition,
  type CardSort,
  type OrderedSort,
} from "./card-order";

export type LibrarySort = CardSort;
export type { OrderedSort };
export const LIBRARY_SORTS = CARD_SORTS;

function text(row: Record<string, unknown>, key: string, maximum = 2048): string {
  const value = row[key];
  if (typeof value !== "string" || value.length > maximum) throw new Error("invalid_response");
  return value;
}

function number(value: unknown, maximum = 253402300799999): number | null {
  if (value === null) return null;
  if (typeof value !== "number" || !Number.isSafeInteger(value) || value < 0 || value > maximum)
    throw new Error("invalid_response");
  return value;
}

export function libraryArtwork(raw: string): string {
  if (!raw) return "";
  if (isLocalArtwork(raw) || isPhotoURL(raw)) return raw;
  const url = new URL(raw);
  if (
    url.protocol !== "https:" ||
    (!url.hostname.endsWith(".yotoplay.com") && url.hostname !== "cdn.yoto.io") ||
    url.username ||
    url.password ||
    url.port ||
    url.hash
  )
    throw new Error("invalid_response");
  if (!validImageQuery(raw, url)) throw new Error("invalid_response");
  return raw;
}

function validImageQuery(raw: string, url: URL): boolean {
  if (!raw.includes("?")) return true;
  const entries = [...url.searchParams.entries()];
  const width = url.searchParams.get("width") ?? "";
  return (
    entries.length === 1 &&
    entries[0]?.[0] === "width" &&
    /^\d+$/.test(width) &&
    Number(width) >= 1 &&
    Number(width) <= 4000
  );
}

export function decodeLibraryCard(value: unknown): LibraryCard {
  const row = record(value);
  const id = text(row, "id", 32),
    kind = text(row, "kind", 16),
    title = text(row, "title", 512);
  if (!validCardID(id) || !title.trim() || !["official", "myo", "other"].includes(kind))
    throw new Error("invalid_response");
  const photo = row["photo_url"];
  if (photo !== undefined && (typeof photo !== "string" || !isPhotoURL(photo)))
    throw new Error("invalid_response");
  const artwork =
    typeof photo === "string"
      ? {
          photo_url: photo,
          digital_cover_url: libraryArtwork(
            row["digital_cover_url"] === undefined ? "" : text(row, "digital_cover_url"),
          ),
        }
      : {};
  return {
    ...shelfPosition(row["shelf_position"]),
    ...artwork,
    id,
    title,
    kind,
    cover_url: libraryArtwork(text(row, "cover_url")),
    author: text(row, "author"),
    series: text(row, "series", 1024),
    description: text(row, "description", 16000),
    duration: number(row["duration"], 31536000),
    added_at: number(row["added_at"]),
    changed_at: number(row["changed_at"]),
    played_at: number(row["played_at"]),
  };
}

export function decodeLibrary(value: unknown): LibraryView {
  const row = record(value),
    status = text(row, "status", 32),
    synced = number(row["synced_at"]);
  if (
    !["ready", "not_linked", "needs_sign_in", "refreshing"].includes(status) ||
    synced === null ||
    !Array.isArray(row["cards"]) ||
    row["cards"].length > 10000
  )
    throw new Error("invalid_response");
  const cards = row["cards"].map(decodeLibraryCard);
  if (
    new Set(cards.map((card) => card.id)).size !== cards.length ||
    (status !== "ready" && cards.length > 0)
  )
    throw new Error("invalid_response");
  return {
    status,
    cards,
    synced_at: synced,
    quarantine_enabled: row["quarantine_enabled"] === true,
    embargo_policy: row["embargo_policy"] ? decodePolicy(row["embargo_policy"]) : null,
    memberships: decodeList(row["memberships"], decodeGiftRef, 10000),
    quarantined: decodeList(row["quarantined"], decodeGift, 10000),
    additions: decodeList(row["additions"], decodeAddition, 20),
  };
}

function decodeList<T>(value: unknown, decode: (value: unknown) => T, maximum: number): T[] {
  if (value == null) return [];
  if (!Array.isArray(value) || value.length > maximum) throw new Error("invalid_response");
  return value.map(decode);
}

function decodePolicy(value: unknown): EmbargoPolicy {
  const row = record(value),
    scope = text(row, "scope"),
    release = text(row, "release"),
    days = number(row["days"], 3650);
  if (
    !["official", "myo", "all"].includes(scope) ||
    !["play", "manual", "delay"].includes(release) ||
    !days
  )
    throw new Error("invalid_response");
  return { scope, release, days };
}

function decodeGiftRef(value: unknown): GiftRef {
  const gift = record(value),
    id = text(gift, "id", 32),
    seen = number(gift["first_seen"]);
  if (!validCardID(id) || seen === null) throw new Error("invalid_response");
  return { id, first_seen: seen };
}

function decodeGift(value: unknown): QuarantinedCard {
  const row = record(value),
    raw = row["reveal_at"] ?? 0;
  const reveal = raw === -1 ? -1 : number(raw);
  if (reveal === null) throw new Error("invalid_response");
  return {
    gift: decodeGiftRef(row["gift"]),
    added_at: number(row["added_at"]),
    reveal_at: reveal,
    reveal_date: row["reveal_date"] === undefined ? "" : text(row, "reveal_date", 10),
  };
}

export async function saveEmbargoPolicy(policy: EmbargoPolicy): Promise<LibraryView> {
  return decodeLibrary(await request("/api/v1/library/embargo/policy", policy));
}

export async function setCardEmbargo(change: CardEmbargoChange): Promise<LibraryView> {
  return decodeLibrary(await request("/api/v1/library/embargo/card", change));
}

function decodeAddition(value: unknown): LibraryAddition {
  const row = record(value),
    at = number(row["at"]),
    count = number(row["count"], 10000);
  if (at === null || count === null || count === 0 || typeof row["first_seen"] !== "boolean")
    throw new Error("invalid_response");
  return { at, count, first_seen: row["first_seen"] };
}

export async function changeQuarantine(change: QuarantineChange): Promise<LibraryView> {
  return decodeLibrary(await request("/api/v1/library/quarantine", change));
}

export async function getGiftTitle(gift: GiftRef): Promise<string> {
  return text(record(await request("/api/v1/library/quarantine/title", gift)), "title", 512);
}

// The embargoed cards with their titles and covers, for the card scanner only.
export async function getHeldCards(): Promise<LibraryCard[]> {
  const cards = record(await request("/api/v1/library/quarantine/cards", {}))["cards"];
  if (!Array.isArray(cards) || cards.length > 10000) throw new Error("invalid_response");
  return cards.map(decodeLibraryCard);
}

export async function getLibrary(sync = false, signal?: AbortSignal): Promise<LibraryView> {
  return decodeLibrary(
    await request(
      sync ? "/api/v1/library/sync" : "/api/v1/library",
      sync ? {} : undefined,
      "POST",
      signal,
    ),
  );
}

export function normalizeSearch(value: string): string {
  return value
    .normalize("NFD")
    .replace(/\p{M}/gu, "")
    .toLocaleLowerCase()
    .replace(/[^\p{L}\p{N}]+/gu, " ")
    .trim();
}

export function searchTerms(query: string): string[] {
  return normalizeSearch(query).split(" ").filter(Boolean);
}

function closeWord(a: string, b: string): boolean {
  if (a.length < 4 || Math.abs(a.length - b.length) > 1) return false;
  let i = 0,
    j = 0,
    changes = 0;
  while (i < a.length && j < b.length) {
    if (a[i] === b[j]) {
      i++;
      j++;
      continue;
    }
    if (++changes > 1) return false;
    if (a[i] === b[j + 1] && a[i + 1] === b[j]) {
      i += 2;
      j += 2;
    } else if (a.length > b.length) i++;
    else if (b.length > a.length) j++;
    else {
      i++;
      j++;
    }
  }
  return changes + Number(i < a.length || j < b.length) <= 1;
}

export function matchesSearch(text: string, terms: string[]): boolean {
  const haystack = normalizeSearch(text),
    words = haystack.split(" ");
  return terms.every(
    (term) => haystack.includes(term) || words.some((word) => closeWord(term, word)),
  );
}

/** A title picker keeps its saved choice visible while the parent searches. */
export function pickerCards(
  cards: LibraryCard[],
  query: string,
  selected: string | undefined,
): LibraryCard[] {
  const terms = searchTerms(query);
  return orderCards(
    cards.filter((card) => card.id === selected || matchesSearch(card.title, terms)),
    "title",
    true,
  );
}

export function matchingLibraryCards(
  cards: LibraryCard[],
  query: string,
  contentIDs: ReadonlySet<string> = new Set(),
): LibraryCard[] {
  const terms = searchTerms(query);
  return cards.filter(
    (card) =>
      contentIDs.has(card.id) ||
      matchesSearch([card.title, card.author, card.series, card.description].join(" "), terms),
  );
}

// The order is the one the jukebox page uses too (card-order.ts). A shuffle needs its seed, so
// the Library orders its own shown cards with orderCards.
export function libraryCards(
  cards: LibraryCard[],
  query: string,
  kind: string,
  sort: OrderedSort,
  ascending: boolean,
): LibraryCard[] {
  return orderCards(
    matchingLibraryCards(cards, query).filter((card) => kind === "all" || card.kind === kind),
    sort,
    ascending,
  );
}
