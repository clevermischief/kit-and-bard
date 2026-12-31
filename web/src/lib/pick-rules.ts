// The rules of Picks: a small, random choice of cards to show a child, with a few of
// their favourites mixed in. Shared by the Library, the Quick-Launch drawer and the jukebox
// page, so a change here changes all three. Favourites and star ratings are set by
// adults; nothing here reads History. Pure: the callers bring the cards.
import type { Listener } from "./api/types.gen";
import { browserRandom, newSeed, randomIndex, shuffled, type RandomSource } from "./shuffle";

export const MIN_PICKS = 4;
export const MAX_PICKS = 9;
// How many earlier sets New picks keeps away from, while the library has enough other cards.
export const REMEMBERED_SETS = 3;

/** What a pick reads of a card. */
export interface PickCard {
  id: string;
  series: string;
}

/** The household favourites, and each card's listener favourites and stars. */
export interface FavouriteFacts {
  summaries: ReadonlyMap<string, { pinned: boolean }>;
  listeners: {
    cards: readonly { card_id: string; listeners: readonly number[]; stars: number }[];
  } | null;
}

// pickCount fits the picks to the screen: two rows of three on a phone, three rows on a tall
// screen, two by two on a very small one. The sheet is the full width on phones and at most
// 32rem (512 px) elsewhere; each tile is a cover in Yoto's 250:396 shape with a title under it.
export function pickCount(width: number, height: number): number {
  const phone = width < 640;
  const content = (phone ? width : Math.min(512, width - 32)) - 40;
  const columns = content < 300 ? 2 : 3;
  const tile = (((content - (columns - 1) * 10) / columns) * 396) / 250 + 50;
  const room = (phone ? height * 0.92 : height - 32) - 260;
  const rows = Math.min(3, Math.max(2, Math.floor(room / tile)));
  return Math.min(MAX_PICKS, Math.max(MIN_PICKS, columns * rows));
}

// favouriteShare is how many of the picks come from favourites: a few, so most are a surprise.
export function favouriteShare(count: number, chosen: boolean): number {
  if (!chosen) return count >= 8 ? 2 : 1;
  return count >= 8 ? 3 : 2;
}

// linkedListeners are the profiles linked to a player.
export function linkedListeners(
  listeners: readonly Pick<Listener, "id" | "players">[],
  playerID: string,
): number[] {
  return listeners
    .filter((listener) => listener.players.includes(playerID))
    .map((listener) => listener.id);
}

// favouriteWeights gives each favourite in the pool a weight of 1 plus its stars. With listeners
// chosen, their favourites count; with nobody chosen, household favourites and anyone's.
export function favouriteWeights(
  pool: readonly PickCard[],
  source: FavouriteFacts,
  who: readonly number[],
): Map<string, number> {
  const entries = new Map(source.listeners?.cards.map((card) => [card.card_id, card]) ?? []);
  const weights = new Map<string, number>();
  for (const card of pool) {
    const entry = entries.get(card.id),
      listeners = entry?.listeners ?? [];
    const liked =
      who.length > 0
        ? listeners.some((id) => who.includes(id))
        : source.summaries.get(card.id)?.pinned === true || listeners.length > 0;
    if (liked) weights.set(card.id, 1 + (entry?.stars ?? 0));
  }
  return weights;
}

function weighted<T extends PickCard>(
  candidates: readonly T[],
  weights: ReadonlyMap<string, number>,
  random: RandomSource,
): T | undefined {
  const total = candidates.reduce((sum, card) => sum + (weights.get(card.id) ?? 1), 0);
  if (total === 0) return undefined;
  let target = randomIndex(total, random);
  for (const card of candidates) {
    target -= weights.get(card.id) ?? 1;
    if (target < 0) return card;
  }
  return candidates.at(-1);
}

type Rule = (card: PickCard, series: ReadonlySet<string>) => boolean;

// draw takes up to want cards, trying each rule in turn until enough are found.
interface Draw<T extends PickCard> {
  pool: readonly T[];
  weights: ReadonlyMap<string, number>;
  random: RandomSource;
}

function draw<T extends PickCard>(
  { pool, weights, random }: Draw<T>,
  want: number,
  picked: T[],
  rules: Rule[],
): void {
  const goal = picked.length + want;
  for (const rule of rules) {
    while (picked.length < goal) {
      const taken = new Set(picked.map((card) => card.id)),
        series = new Set(picked.map((card) => card.series).filter(Boolean));
      const card = weighted(
        pool.filter((card) => !taken.has(card.id) && rule(card, series)),
        weights,
        random,
      );
      if (!card) break;
      picked.push(card);
    }
  }
}

export interface PickRequest<T extends PickCard> {
  pool: readonly T[];
  weights: ReadonlyMap<string, number>;
  count: number;
  favourites: number;
  avoid: ReadonlySet<string>;
}

// pickCards draws the favourites first (more stars, more likely), then fills the rest at random.
// Cards from recent sets and a second card from the same series are avoided while others remain;
// favourites may come back, since a child may have only a few.
export function pickCards<T extends PickCard>(
  request: PickRequest<T>,
  random: RandomSource = browserRandom,
): T[] {
  const { pool, weights, count, avoid } = request;
  const fresh: Rule = (card) => !avoid.has(card.id);
  const varied: Rule = (card, series) =>
    fresh(card, series) && (!card.series || !series.has(card.series));
  const picked: T[] = [];
  draw(
    { pool: pool.filter((card) => weights.has(card.id)), weights, random },
    Math.min(request.favourites, count),
    picked,
    [varied, fresh, () => true],
  );
  draw({ pool, weights: new Map(), random }, count - picked.length, picked, [
    varied,
    fresh,
    () => true,
  ]);
  return shuffled(picked, newSeed(random));
}
