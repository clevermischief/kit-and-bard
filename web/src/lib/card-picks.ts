// Picks on the dashboard: the Library and the Quick-Launch drawer load their cards,
// archive marks and listener favourites here. The rules themselves are in pick-rules.ts,
// shared with the jukebox page. Archived cards are left out.
import type { AnnotationSummary, LibraryCard, ListenerOverview } from "./api/types.gen";
import { filterLibraryCards, getAnnotations } from "./card-annotations";
import { getLibrary } from "./library";
import { getListeners } from "./listeners";

export {
  favouriteShare,
  favouriteWeights,
  linkedListeners,
  MAX_PICKS,
  MIN_PICKS,
  pickCards,
  pickCount,
  REMEMBERED_SETS,
} from "./pick-rules";
export type { FavouriteFacts, PickCard, PickRequest } from "./pick-rules";

export interface PickSource {
  cards: LibraryCard[];
  summaries: ReadonlyMap<string, AnnotationSummary>;
  listeners: ListenerOverview | null;
}

// activeCards is the pool: every card still in the library (not archived).
export function activeCards(source: PickSource): LibraryCard[] {
  return filterLibraryCards(source.cards, source.summaries, "library");
}

// loadPickSource reads the library, its archive marks and the listener favourites. Picks still
// work without the listeners (everything is random then).
export async function loadPickSource(signal: AbortSignal): Promise<PickSource> {
  const [library, annotations, listeners] = await Promise.all([
    getLibrary(),
    getAnnotations(signal),
    getListeners().catch(() => null),
  ]);
  signal.throwIfAborted();
  if (library.status !== "ready") throw new Error("library_unavailable");
  return {
    cards: library.cards,
    summaries: new Map(annotations.cards.map((item) => [item.card_id, item])),
    listeners,
  };
}
