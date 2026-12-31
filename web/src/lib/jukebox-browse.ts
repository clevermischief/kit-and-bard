// Browsing on the jukebox page: quick sorts in the Library's own order
// (card-order.ts), Most popular from the household's last 30 days, Pick for me with the
// Library's rules (pick-rules.ts), and layouts that fit the screen without scrolling. Each
// visit starts blank: only the screen's look is remembered.
import type { HeraldCard, HeraldPerson } from "./api/types.gen";
import { orderCards } from "./card-order";
import { linkedListeners, type FavouriteFacts } from "./pick-rules";
import { applyTheme, parseTheme, type Theme } from "./theme";

/** The quick sorts, as pairs one button flips between. Last played, with its own button
 * under Pick for me, is the default. */
export type JukeboxSort = "recent" | "popular" | "newest" | "oldest" | "az" | "za" | "shuffle";
export const DEFAULT_SORT: JukeboxSort = "recent";
export const SORT_BUTTONS = [
  ["popular"],
  ["newest", "oldest"],
  ["az", "za"],
  ["shuffle"],
] as const satisfies readonly (readonly JukeboxSort[])[];

/** The sort a button gives when tapped: its first one, or the other one of its pair. */
export function nextSort(button: readonly JukeboxSort[], current: JukeboxSort): JukeboxSort {
  const at = button.indexOf(current);
  return at < 0 ? (button[0] ?? current) : (button[(at + 1) % button.length] ?? current);
}

/** The orders the server ranks for whoever is listening: most listened and most recently
 * played in the last 30 days. */
export interface Ranked {
  popular: readonly string[];
  recent: readonly string[];
}
export const NOT_RANKED: Ranked = { popular: [], recent: [] };

// The ranked cards first in their order, then the rest by a sort of their own.
function rankedFirst(
  cards: readonly HeraldCard[],
  order: readonly string[],
  rest: (cards: HeraldCard[]) => HeraldCard[],
): HeraldCard[] {
  const rank = new Map(order.map((id, index) => [id, index]));
  const ranked = cards
    .filter((card) => rank.has(card.id))
    .sort((a, b) => (rank.get(a.id) ?? 0) - (rank.get(b.id) ?? 0));
  return [...ranked, ...rest(cards.filter((card) => !rank.has(card.id)))];
}

/** The cards in a quick sort's order. Most popular puts the ranked cards first and the rest
 * newest first. Last played puts the recently played first, then the rest by when the
 * household last played them; Shuffle holds still until a new seed is drawn. */
export function jukeboxOrder(
  cards: readonly HeraldCard[],
  sort: JukeboxSort,
  seed: number,
  ranked: Ranked = NOT_RANKED,
): HeraldCard[] {
  switch (sort) {
    case "popular":
      return rankedFirst(cards, ranked.popular, (rest) => orderCards(rest, "added_at", false));
    case "recent":
      return rankedFirst(cards, ranked.recent, (rest) => orderCards(rest, "played_at", false));
    case "newest":
      return orderCards(cards, "added_at", false);
    case "oldest":
      return orderCards(cards, "added_at", true);
    case "az":
      return orderCards(cards, "title", true);
    case "za":
      return orderCards(cards, "title", false);
    case "shuffle":
      return orderCards(cards, "shuffle", true, seed);
  }
}

/** Whose listening Most popular and Pick for me follow: the chosen child, else the chosen
 * player, else the household. */
export interface Listening {
  person: number | null;
  player: string;
}

export function popularQuery(listening: Listening): string {
  if (listening.person !== null) return `?person=${listening.person}`;
  return listening.player ? `?player=${encodeURIComponent(listening.player)}` : "";
}

/** The children Pick for me favours: the chosen one, else those linked to the chosen player. */
export function picksFor(listening: Listening, people: readonly HeraldPerson[]): number[] {
  if (listening.person !== null) return [listening.person];
  return listening.player ? linkedListeners(people, listening.player) : [];
}

/** The household and people's favourites, in the shape the Library's picks read. */
export function jukeboxFavourites(cards: readonly HeraldCard[]): FavouriteFacts {
  return {
    summaries: new Map(cards.map((card) => [card.id, { pinned: card.favourite }])),
    listeners: {
      cards: cards.map((card) => ({ card_id: card.id, listeners: card.people, stars: card.stars })),
    },
  };
}

export interface Grid {
  columns: number;
  rows: number;
}
/** A picks grid also says how wide each cover tile can be. */
export interface PicksGrid extends Grid {
  tile: number;
}

// A pick is a cover in Yoto's 250:396 shape with up to three lines of title under it.
const PICK_ASPECT = 250 / 490;

/**
 * The picks grid that fits a box with no scrolling: four to nine covers, as many as stay at
 * least 110 px wide, otherwise the four largest that fit.
 */
export function picksGrid(width: number, height: number, gap = 12): PicksGrid {
  let best: PicksGrid = { columns: 2, rows: 2, tile: 0 };
  let largest = best;
  for (let rows = 1; rows <= 3; rows++) {
    for (let columns = 2; columns <= 5; columns++) {
      const count = rows * columns;
      if (count < 4 || count > 9) continue;
      const tile = Math.min(
        (width - (columns - 1) * gap) / columns,
        ((height - (rows - 1) * gap) / rows) * PICK_ASPECT,
      );
      const option = { columns, rows, tile };
      if (tile > largest.tile) largest = option;
      if (
        tile >= 110 &&
        (count > best.columns * best.rows ||
          (count === best.columns * best.rows && tile > best.tile))
      )
        best = option;
    }
  }
  const chosen = best.tile > 0 ? best : largest;
  return { columns: chosen.columns, rows: chosen.rows, tile: Math.floor(chosen.tile) };
}

/** How many tiles of at least the given size fit a box, as a grid with no scrolling. */
export function tileGrid(
  width: number,
  height: number,
  minWidth: number,
  minHeight: number,
  gap = 10,
): Grid {
  return {
    columns: Math.max(1, Math.floor((width + gap) / (minWidth + gap))),
    rows: Math.max(1, Math.floor((height + gap) / (minHeight + gap))),
  };
}

const THEME_KEY = "kb-jukebox-theme";

/** This screen's own look, or "" when it has not chosen one. */
export function loadScreenTheme(): Theme | "" {
  try {
    const value = globalThis.localStorage.getItem(THEME_KEY) ?? "";
    return value ? parseTheme(value) : "";
  } catch {
    return "";
  }
}

export function saveScreenTheme(theme: Theme): void {
  try {
    globalThis.localStorage.setItem(THEME_KEY, theme);
  } catch {
    /* remembered only for this visit */
  }
}

/** The look to show: the address's ?theme= first, then this screen's choice, then the parent's. */
export function pageLook(address: Theme | "", screen: Theme | "", parent: Theme): Theme {
  return address || screen || parent;
}

export function showTheme(theme: Theme): void {
  applyTheme(document.documentElement, theme);
}
