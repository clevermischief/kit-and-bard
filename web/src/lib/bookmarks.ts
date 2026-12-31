import { validCardID } from "./card-id";
import { record } from "./api";
import { getCardDetail, cardPlayObserved, cardRuntime } from "./card-detail";
import type { Point, View, PlayerView, CardDetail, BookmarkPlayRequest } from "./api/types.gen";
import { m } from "./paraglide/messages.js";

function text(row: Record<string, unknown>, key: string, max = 512): string {
  const value = row[key];
  if (typeof value !== "string" || value.length > max) throw new Error("invalid_response");
  return value;
}
function number(value: unknown, maximum: number): number {
  if (typeof value !== "number" || !Number.isSafeInteger(value) || value < 0 || value > maximum)
    throw new Error("invalid_response");
  return value;
}
export function decodePoint(value: unknown): Point {
  const row = record(value),
    card_id = text(row, "card_id", 32),
    id = text(row, "id", 128),
    at = number(row["observed_at"], 253402300799999);
  if (!validCardID(card_id) || !id || at === 0) throw new Error("invalid_response");
  const chapter_key = text(row, "chapter_key", 128),
    track_key = text(row, "track_key", 128);
  if (!chapter_key || !track_key) throw new Error("invalid_response");
  return {
    id,
    card_id,
    chapter_key,
    track_key,
    chapter_title: text(row, "chapter_title"),
    track_title: text(row, "track_title"),
    player_id: text(row, "player_id", 128),
    player_name: text(row, "player_name"),
    observed_at: at,
    position: number(row["position"], 31536000),
  };
}
export function decodeBookmark(value: unknown, cardID: string): View {
  const row = record(value);
  if (
    row["card_id"] !== cardID ||
    typeof row["enabled"] !== "boolean" ||
    !Array.isArray(row["points"]) ||
    row["points"].length > 4
  )
    throw new Error("invalid_response");
  const points = row["points"].map(decodePoint);
  if (
    points.some((p) => p.card_id !== cardID) ||
    new Set(points.map((p) => p.id)).size !== points.length
  )
    throw new Error("invalid_response");
  return {
    card_id: cardID,
    enabled: row["enabled"],
    revision: number(row["revision"], Number.MAX_SAFE_INTEGER),
    points,
  };
}
async function bookmarkRequest(
  cardID: string,
  signal: AbortSignal,
  body?: { enabled: boolean; revision: number },
): Promise<View> {
  const response = await fetch(
    `/api/v1/cards/${encodeURIComponent(cardID)}/bookmark`,
    body === undefined
      ? { signal, credentials: "same-origin", cache: "no-store" }
      : {
          signal,
          method: "PUT",
          credentials: "same-origin",
          cache: "no-store",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(body),
        },
  );
  if (!response.ok)
    throw new Error(response.status === 409 ? "bookmark_changed" : "bookmark_unavailable");
  const value: unknown = await response.json();
  return decodeBookmark(value, cardID);
}
export function getBookmark(cardID: string, signal: AbortSignal): Promise<View> {
  return bookmarkRequest(cardID, signal);
}
export function setBookmark(view: View, enabled: boolean, signal: AbortSignal): Promise<View> {
  return bookmarkRequest(view.card_id, signal, { enabled, revision: view.revision });
}
export function bookmarkSuggested(detail: CardDetail): boolean {
  return detail.metadata.some(
    (row) => row.key === "category" && row.value.toLowerCase() === "stories",
  );
}
export function bookmarkLabel(point: Point): string {
  return m.bookmark_position({
    chapter: point.chapter_title || point.chapter_key,
    time: cardRuntime(point.position),
  });
}
export function bookmarkCanStart(player: PlayerView): boolean {
  return (
    player.connection === "online" &&
    player.can_start_card &&
    /^[a-f0-9]{64}$/.test(player.control_revision)
  );
}
export interface BookmarkAttempt {
  revision: string;
  card: string;
  chapter: string;
  track: string;
  seconds?: number;
  positionAt?: number;
}

export function bookmarkSelection(
  detail: CardDetail,
  point: Point | null,
): { chapter: string; track: string; seconds: number } | null {
  const chapter = point?.chapter_key ?? detail.chapters[0]?.key;
  const track = point?.track_key ?? detail.chapters[0]?.tracks[0]?.key;
  const seconds = point?.position ?? 0;
  const node = detail.chapters.find((c) => c.key === chapter)?.tracks.find((t) => t.key === track);
  if (!detail.contents_available || !chapter || !track || !seekableNode(node, seconds)) return null;
  return { chapter, track, seconds };
}

function seekableNode(
  node: CardDetail["chapters"][number]["tracks"][number] | undefined,
  seconds: number,
): boolean {
  return (
    node !== undefined &&
    node.type !== "stream" &&
    node.duration !== null &&
    node.duration > seconds
  );
}

function bookmarkPlayBody(
  options: { point: Point | null; startOver: boolean; shortcut: boolean; player: PlayerView },
  detail: CardDetail,
): BookmarkPlayRequest {
  const point = options.startOver ? null : options.point;
  return {
    player_id: options.player.id,
    control_revision: options.player.control_revision,
    detail_revision: detail.revision,
    point_id: point ? point.id : "",
    observed_at: point ? point.observed_at : 0,
    start_over: options.startOver,
    shortcut: options.shortcut,
  };
}

export async function launchBookmark(options: {
  cardID: string;
  point: Point | null;
  startOver: boolean;
  shortcut: boolean;
  player: PlayerView;
  current: () => PlayerView | undefined;
  signal: AbortSignal;
  onsending: () => void;
}): Promise<BookmarkAttempt> {
  const { player, signal } = options;
  if (!bookmarkCanStart(player)) throw new Error("player_changed");
  const detail = await getCardDetail(options.cardID, signal);
  signal.throwIfAborted();
  const current = options.current();
  if (
    !current ||
    !bookmarkCanStart(current) ||
    current.id !== player.id ||
    current.control_revision !== player.control_revision
  )
    throw new Error("player_changed");
  const selection = bookmarkSelection(detail, options.startOver ? null : options.point);
  if (!selection || (!options.startOver && !options.point)) throw new Error("bookmark_unavailable");
  const body = bookmarkPlayBody(options, detail);
  options.onsending();
  const response = await fetch(
    `/api/v1/cards/${encodeURIComponent(options.cardID)}/bookmark/play`,
    {
      signal,
      method: "POST",
      credentials: "same-origin",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(body),
    },
  );
  if (response.status !== 202) throw new Error("bookmark_unconfirmed");
  const receipt = record((await response.json()) as unknown);
  if (receipt["status"] !== "sent") throw new Error("bookmark_unconfirmed");
  return {
    revision: player.control_revision,
    card: options.cardID,
    ...selection,
    positionAt: player.position_observed_at ?? 0,
  };
}

export function bookmarkObserved(player: PlayerView, attempt: BookmarkAttempt): boolean {
  if (!cardPlayObserved(player, attempt)) return false;
  if (attempt.seconds === undefined) return true;
  return (
    (player.position_observed_at ?? 0) > (attempt.positionAt ?? 0) &&
    player.position !== null &&
    player.position >= Math.max(0, attempt.seconds - 1) &&
    player.position <= attempt.seconds + 15
  );
}
