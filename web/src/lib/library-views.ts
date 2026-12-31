// Which cards the Library shows: the location views, household favourites (the
// pin), any favourite or one listener's, optionally with a minimum star rating. Favourite
// views show cards in the library only; archived cards keep their favourites and rating.
import type { AnnotationSummary, LibraryCard, ListenerCard } from "./api/types.gen";
import { filterLibraryCards, type LibraryCollection } from "./card-annotations";
import { favourite, isFavouriteView, rated, type FavouriteView } from "./listeners";

export type LibraryShow = LibraryCollection | FavouriteView;

export function showCards(
  cards: LibraryCard[],
  summaries: ReadonlyMap<string, AnnotationSummary>,
  listeners: ReadonlyMap<string, ListenerCard>,
  show: LibraryShow,
  minStars: number,
): LibraryCard[] {
  const placed =
    isFavouriteView(show) && show !== "pinned"
      ? filterLibraryCards(cards, summaries, "library").filter((card) =>
          favourite(show, summaries.get(card.id)?.pinned === true, listeners.get(card.id)),
        )
      : filterLibraryCards(
          cards,
          summaries,
          show === "pinned" ? "pinned" : (show as LibraryCollection),
        );
  return minStars > 0 ? placed.filter((card) => rated(listeners.get(card.id), minStars)) : placed;
}

// isFavourite is what a card tile marks: a household favourite or any listener's.
export function isFavourite(
  summary: AnnotationSummary | undefined,
  entry: ListenerCard | undefined,
): boolean {
  return summary?.pinned === true || (entry?.listeners.length ?? 0) > 0;
}
