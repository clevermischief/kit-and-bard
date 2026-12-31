// The Studio card library: the household's own MYO cards with their tracks in card
// order, covers and icons from this server's artwork cache, searched the way Library is,
// and Listen on the parent's device through an address Yoto signs.
import { record } from "./api";
import type {
  BuilderAudio,
  BuilderDraftView,
  BuilderLibrary,
  BuilderLibraryCard,
  BuilderLibraryTrack,
  BuilderLimits,
  Item,
} from "./api/types.gen";
import { BuilderError, decodeAudio, decodeDraftView } from "./builder";
import { matchesSearch, searchTerms } from "./library";

const MAX_ID = Number.MAX_SAFE_INTEGER;

function str(value: unknown, max: number): string {
  if (typeof value !== "string" || value.length > max) throw new Error("invalid_response");
  return value;
}

function num(value: unknown, max = MAX_ID): number {
  if (typeof value !== "number" || !Number.isSafeInteger(value) || value < 0 || value > max)
    throw new Error("invalid_response");
  return value;
}

function bool(value: unknown): boolean {
  if (typeof value !== "boolean") throw new Error("invalid_response");
  return value;
}

// localImage accepts only this server's artwork addresses, so no other host is contacted.
function localImage(value: unknown): string {
  const url = str(value, 200);
  if (url !== "" && !url.startsWith("/api/v1/artwork/")) throw new Error("invalid_response");
  return url;
}

function decodeTrack(value: unknown): BuilderLibraryTrack {
  const row = record(value);
  const stream = str(row["stream_url"], 2048);
  if (stream !== "" && !/^https?:\/\//.test(stream)) throw new Error("invalid_response");
  return {
    chapter: num(row["chapter"], 100000),
    chapter_key: str(row["chapter_key"], 128),
    track_key: str(row["track_key"], 128),
    chapter_title: str(row["chapter_title"], 2000),
    label: str(row["label"], 200),
    title: str(row["title"], 2000),
    audio: row["audio"] === null || row["audio"] === undefined ? null : decodeAudio(row["audio"]),
    stream_url: stream,
    icon: str(row["icon"], 200),
    icon_url: localImage(row["icon_url"]),
  };
}

function decodeCard(value: unknown): BuilderLibraryCard {
  const row = record(value);
  const tracks = row["tracks"];
  if (!Array.isArray(tracks) || tracks.length > 20000) throw new Error("invalid_response");
  return {
    id: str(row["id"], 32),
    title: str(row["title"], 2000),
    cover_url: localImage(row["cover_url"]),
    updated_at: num(row["updated_at"]),
    revision_count: num(row["revision_count"] ?? 0),
    changed_at: num(row["changed_at"] ?? 0),
    has_draft: bool(row["has_draft"] ?? false),
    external_changes: bool(row["external_changes"] ?? false),
    archived: bool(row["archived"] ?? false),
    made_here: bool(row["made_here"]),
    editable: bool(row["editable"]),
    can_undo: bool(row["can_undo"]),
    chapters: num(row["chapters"], 100000),
    seconds: num(row["seconds"]),
    bytes: num(row["bytes"]),
    tracks: tracks.map(decodeTrack),
  };
}

export function decodeLibrary(value: unknown): BuilderLibrary {
  const row = record(value);
  const cards = row["cards"],
    uploads = row["uploads"];
  if (
    !Array.isArray(cards) ||
    cards.length > 5000 ||
    !Array.isArray(uploads) ||
    uploads.length > 1000
  )
    throw new Error("invalid_response");
  return {
    cards: cards.map(decodeCard),
    indexing: bool(row["indexing"]),
    indexed_at: num(row["indexed_at"]),
    uploads: uploads.map((v) => {
      const u = record(v);
      return {
        audio: decodeAudio(u["audio"]),
        title: str(u["title"], 2000),
        source: str(u["source"], 16),
        source_card_id: str(u["source_card_id"], 32),
        added_at: num(u["added_at"]),
      } satisfies BuilderAudio;
    }),
  };
}

export async function libraryRequest(
  path: string,
  method: string,
  body?: unknown,
): Promise<unknown> {
  const response = await fetch(path, {
    method,
    credentials: "same-origin",
    cache: "no-store",
    ...(method === "GET"
      ? {}
      : { headers: { "Content-Type": "application/json" }, body: JSON.stringify(body ?? {}) }),
  });
  if (!response.ok) {
    let code = "request_failed";
    try {
      const row = record(await response.json());
      if (typeof row["error"] === "string") code = row["error"];
    } catch {
      /* keep the generic code */
    }
    throw new BuilderError(code);
  }
  return response.json();
}

export async function getCardLibrary(): Promise<BuilderLibrary> {
  return decodeLibrary(await libraryRequest("/api/v1/builder/library", "GET"));
}
export async function refreshCardLibrary(): Promise<void> {
  await libraryRequest("/api/v1/builder/library/refresh", "POST");
}

// listenAddress asks for a playable address for one track; it is used at once, never kept.
export async function listenAddress(cardID: string, track: BuilderLibraryTrack): Promise<string> {
  const row = record(
    await libraryRequest(`/api/v1/builder/library/${encodeURIComponent(cardID)}/listen`, "POST", {
      chapter_key: track.chapter_key,
      track_key: track.track_key,
    }),
  );
  const url = str(row["url"], 8192);
  if (!url.startsWith("https://")) throw new Error("invalid_response");
  return url;
}

// usable reports whether a track can go into a draft: uploaded audio or a stream.
export const usable = (t: BuilderLibraryTrack): boolean => t.audio !== null || t.stream_url !== "";

// trackTitle is the title a track brings into a draft: its own, else its chapter's.
export const trackTitle = (t: BuilderLibraryTrack): string =>
  t.title.trim() || t.chapter_title.trim();

// trackItem is a draft chapter made from a library track: its title, icon and audio or
// stream, or null for a track that cannot be used again.
export function trackItem(track: BuilderLibraryTrack): Item | null {
  if (!usable(track)) return null;
  const item: Item = { title: trackTitle(track) };
  if (track.icon) item.icon = track.icon;
  if (track.audio) item.audio = { ...track.audio };
  else item.stream = { url: track.stream_url };
  return item;
}

// searchCards keeps the cards whose title, chapter titles or track titles match, as Library
// matches: accents ignored and one small typo allowed. Every card matches an empty search.
export function searchCards(cards: BuilderLibraryCard[], query: string): BuilderLibraryCard[] {
  const terms = searchTerms(query);
  if (terms.length === 0) return cards;
  return cards.filter((card) =>
    matchesSearch(
      [card.title, ...card.tracks.flatMap((t) => [t.chapter_title, t.title])].join(" "),
      terms,
    ),
  );
}

// matchingTracks marks the tracks a search names, so an opened card can point them out.
export function matchingTracks(card: BuilderLibraryCard, query: string): Set<number> {
  const terms = searchTerms(query),
    found = new Set<number>();
  if (terms.length === 0) return found;
  card.tracks.forEach((t, i) => {
    if (matchesSearch(`${t.chapter_title} ${t.title}`, terms)) found.add(i);
  });
  return found;
}

export interface Fullness {
  tracks: number;
  tracksMax: number;
  seconds: number;
  secondsMax: number;
  mb: number;
  mbMax: number;
}

// fullness is how much of a card's room is used, against the published limits.
export function fullness(card: BuilderLibraryCard, limits: BuilderLimits): Fullness {
  return {
    tracks: card.tracks.length,
    tracksMax: limits.tracks,
    seconds: card.seconds,
    secondsMax: limits.card_seconds,
    mb: Math.round(card.bytes / (1 << 20)),
    mbMax: Math.round(limits.card_bytes / (1 << 20)),
  };
}

// editCard opens one of the household's own cards as a draft, or the draft already editing
// it.
export async function editCard(cardID: string): Promise<BuilderDraftView> {
  return decodeDraftView(
    await libraryRequest(`/api/v1/builder/library/${encodeURIComponent(cardID)}/edit`, "POST"),
  );
}
