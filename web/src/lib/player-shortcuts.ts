import { validCardID } from "./card-id";
import { record } from "./api";
import { libraryArtwork } from "./library";
import { getCardDetail } from "./card-detail";
import { decodePoint, launchBookmark, bookmarkCanStart, type BookmarkAttempt } from "./bookmarks";
import type {
  Card as ShortcutCard,
  List as ShortcutList,
  PlayerView,
  CardPlayRequest,
} from "./api/types.gen";

function text(row: Record<string, unknown>, key: string, max: number): string {
  const value = row[key];
  if (typeof value !== "string" || value.length > max) throw new Error("invalid_response");
  return value;
}

function decodeCards(value: unknown): ShortcutCard[] {
  if (!Array.isArray(value) || value.length > 24) throw new Error("invalid_response");
  const cards = value.map((value: unknown) => {
    const row = record(value),
      id = text(row, "id", 32),
      title = text(row, "title", 512),
      at = row["observed_at"];
    if (
      !validCardID(id) ||
      !title.trim() ||
      typeof at !== "number" ||
      !Number.isSafeInteger(at) ||
      at < 0 ||
      at > 253402300799999
    )
      throw new Error("invalid_response");
    const bookmark =
      row["bookmark"] === undefined || row["bookmark"] === null
        ? undefined
        : decodePoint(row["bookmark"]);
    if (bookmark && bookmark.card_id !== id) throw new Error("invalid_response");
    return {
      id,
      title,
      observed_at: at,
      cover_url: libraryArtwork(text(row, "cover_url", 2048)),
      ...(bookmark ? { bookmark } : {}),
    };
  });
  if (new Set(cards.map((c) => c.id)).size !== cards.length) throw new Error("invalid_response");
  return cards;
}

export function decodeShortcuts(value: unknown, playerID: string): ShortcutList {
  const row = record(value);
  if (text(row, "player_id", 128) !== playerID) throw new Error("invalid_response");
  return {
    player_id: playerID,
    pinned: decodeCards(row["pinned"]),
    recent: decodeCards(row["recent"]),
  };
}

export async function getShortcuts(playerID: string, signal: AbortSignal): Promise<ShortcutList> {
  const response = await fetch(`/api/v1/players/${encodeURIComponent(playerID)}/shortcuts`, {
    signal,
    credentials: "same-origin",
    cache: "no-store",
  });
  if (!response.ok) throw new Error("shortcuts_unavailable");
  const value: unknown = await response.json();
  return decodeShortcuts(value, playerID);
}

export function shortcutEnabled(player: PlayerView): boolean {
  return bookmarkCanStart(player);
}

export type ShortcutAttempt = BookmarkAttempt;

// Keep the click's revision throughout metadata preparation. Fresh state from a
// physical action cannot silently authorize the earlier click's deferred start.
export async function launchShortcut(options: {
  card: ShortcutCard;
  player: PlayerView;
  current: () => PlayerView;
  signal: AbortSignal;
  onsending: () => void;
  mode?: "continue" | "start_over";
}): Promise<ShortcutAttempt> {
  const { card, player, current, signal } = options;
  if (options.mode)
    return launchBookmark({
      cardID: card.id,
      point: card.bookmark ?? null,
      startOver: options.mode === "start_over",
      shortcut: true,
      player,
      current,
      signal,
      onsending: options.onsending,
    });
  if (!shortcutEnabled(player)) throw new Error("player_changed");
  const detail = await getCardDetail(card.id, signal);
  signal.throwIfAborted();
  if (
    !shortcutEnabled(current()) ||
    current().id !== player.id ||
    current().control_revision !== player.control_revision
  )
    throw new Error("player_changed");
  const body: CardPlayRequest = {
    player_id: player.id,
    control_revision: player.control_revision,
    detail_revision: detail.revision,
    chapter_key: "",
    track_key: "",
  };
  options.onsending();
  const response = await fetch(
    `/api/v1/players/${encodeURIComponent(player.id)}/shortcuts/${encodeURIComponent(card.id)}/play`,
    {
      signal,
      method: "POST",
      credentials: "same-origin",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(body),
    },
  );
  if (response.status !== 202) throw new Error("shortcut_unconfirmed");
  const receipt = record((await response.json()) as unknown);
  if (receipt["status"] !== "sent") throw new Error("shortcut_unconfirmed");
  return { revision: player.control_revision, card: card.id, chapter: "", track: "" };
}
