import { providerCardID, savedCardRef } from "./card-id";
// Listener profiles, their card favourites and the household star rating. Adults set
// all of it; nothing here reads History.
import { dashboardJSON, record } from "./api";
import { SHELL_COLOURS } from "./player-colours";
import type {
  Listener,
  ListenerCard,
  ListenerCardInput,
  ListenerInput,
  ListenerOverview,
} from "./api/types.gen";

export const MAX_STARS = 5;
export const MAX_NAME = 40;

export class ListenerError extends Error {}

function integer(value: unknown, min: number, max: number): number {
  if (typeof value !== "number" || !Number.isSafeInteger(value) || value < min || value > max)
    throw new Error("invalid_response");
  return value;
}

function text(value: unknown, max: number): string {
  if (typeof value !== "string" || [...value].length > max) throw new Error("invalid_response");
  return value;
}

export function decodeListener(value: unknown): Listener {
  // A profile colour is "" or a player shell colour name, painted with its theme token.
  const row = record(value),
    players = row["players"],
    colour = text(row["colour"], 10);
  if (
    !Array.isArray(players) ||
    players.length > 16 ||
    (colour !== "" && !SHELL_COLOURS.some((name) => name === colour))
  )
    throw new Error("invalid_response");
  const name = text(row["name"], MAX_NAME);
  if (!name.trim()) throw new Error("invalid_response");
  return {
    id: integer(row["id"], 1, Number.MAX_SAFE_INTEGER),
    name,
    colour,
    players: players.map((player) => text(player, 128)),
    revision: integer(row["revision"], 1, Number.MAX_SAFE_INTEGER),
  };
}

export function decodeListenerCard(value: unknown): ListenerCard {
  const row = record(value),
    ids = row["listeners"];
  if (!Array.isArray(ids) || ids.length > 12) throw new Error("invalid_response");
  return {
    card_id: savedCardRef(row["card_id"]),
    listeners: ids.map((id) => integer(id, 1, Number.MAX_SAFE_INTEGER)),
    stars: integer(row["stars"], 0, MAX_STARS),
    revision: integer(row["revision"], 0, Number.MAX_SAFE_INTEGER),
  };
}

export function decodeOverview(value: unknown): ListenerOverview {
  const row = record(value),
    listeners = row["listeners"],
    cards = row["cards"];
  if (
    !Array.isArray(listeners) ||
    listeners.length > 12 ||
    !Array.isArray(cards) ||
    cards.length > 20000
  )
    throw new Error("invalid_response");
  return {
    listeners: listeners.map(decodeListener),
    cards: cards.map(decodeListenerCard),
    max_profiles: integer(row["max_profiles"], 1, 100),
    max_favourites: integer(row["max_favourites"], 1, 100000),
  };
}

// call keeps the server's error code so the page can say what went wrong. Every change
// carries a JSON body, which the request guard requires of mutations.
const call = dashboardJSON((code) => new ListenerError(code));

export async function getListeners(): Promise<ListenerOverview> {
  return decodeOverview(await call("/api/v1/listeners", "GET"));
}
export async function createListener(input: ListenerInput): Promise<Listener> {
  return decodeListener(await call("/api/v1/listeners", "POST", input));
}
export async function updateListener(id: number, input: ListenerInput): Promise<Listener> {
  return decodeListener(await call(`/api/v1/listeners/${id}`, "PUT", input));
}
export async function deleteListener(id: number): Promise<void> {
  await call(`/api/v1/listeners/${id}`, "DELETE");
}
export async function saveListenerCard(
  id: string,
  input: ListenerCardInput,
): Promise<ListenerCard> {
  const saved = decodeListenerCard(
    await call(`/api/v1/cards/${providerCardID(id)}/listeners`, "PUT", input),
  );
  if (saved.card_id !== id) throw new Error("invalid_response");
  return saved;
}

// cardIndex maps each saved card to its favourites and rating.
export function cardIndex(overview: ListenerOverview | null): ReadonlyMap<string, ListenerCard> {
  return new Map(overview?.cards.map((card) => [card.card_id, card]) ?? []);
}

// emptyCard is a card never saved here.
export function emptyCard(id: string): ListenerCard {
  return { card_id: id, listeners: [], stars: 0, revision: 0 };
}

// withCard replaces one card in the overview after a save.
export function withCard(overview: ListenerOverview, card: ListenerCard): ListenerOverview {
  return {
    ...overview,
    cards: [...overview.cards.filter((item) => item.card_id !== card.card_id), card],
  };
}

// Library views: household favourites are the pin; "favourites" is any favourite.
export type FavouriteView = "pinned" | "favourites" | `listener:${number}`;

export function isFavouriteView(value: string): value is FavouriteView {
  return value === "pinned" || value === "favourites" || /^listener:[1-9]\d{0,15}$/.test(value);
}

export function favourite(
  view: FavouriteView,
  pinned: boolean,
  entry: ListenerCard | undefined,
): boolean {
  if (view === "pinned") return pinned;
  const listeners = entry?.listeners ?? [];
  if (view === "favourites") return pinned || listeners.length > 0;
  return listeners.includes(Number(view.slice("listener:".length)));
}

// rated keeps cards with at least stars (0 keeps every card).
export function rated(entry: ListenerCard | undefined, stars: number): boolean {
  return stars === 0 || (entry?.stars ?? 0) >= stars;
}

// anyFavourite is every card that is a favourite of any listener.
export function anyFavourite(overview: ListenerOverview | null): ReadonlySet<string> {
  return new Set(
    overview?.cards.filter((card) => card.listeners.length > 0).map((card) => card.card_id) ?? [],
  );
}
