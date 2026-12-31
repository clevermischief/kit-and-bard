import type {
  Annotation,
  AnnotationSummary,
  Annotations,
  CardStreamHealth,
  ContentTitle,
  LibraryCard,
  LibraryView,
  ListenerCard,
} from "../api/types.gen";
import { orderCards } from "../card-order";
import { matchingLibraryCards, type LibrarySort } from "../library";
import { contentMatches } from "../library-contents";
import { showCards, type LibraryShow } from "../library-views";

export type LatestResult<T> =
  { status: "stale" } | { status: "ok"; value: T } | { status: "error" };

export class LatestRequest {
  private controller: AbortController | null = null;

  async run<T>(
    fn: (signal: AbortSignal) => Promise<T>,
    timeoutMs = 10000,
  ): Promise<LatestResult<T>> {
    this.controller?.abort();
    const controller = new AbortController();
    this.controller = controller;
    const timeout = setTimeout(() => controller.abort(), timeoutMs);
    try {
      const value = await fn(controller.signal);
      return this.controller === controller ? { status: "ok", value } : { status: "stale" };
    } catch {
      return this.controller === controller ? { status: "error" } : { status: "stale" };
    } finally {
      clearTimeout(timeout);
    }
  }

  abort() {
    this.controller?.abort();
    this.controller = null;
  }
}

export interface LibraryFilterInput {
  cards: LibraryCard[];
  titles: ContentTitle[];
  query: string;
  hasAnnotations: boolean;
  annotationMap: ReadonlyMap<string, AnnotationSummary>;
  listenerMap: ReadonlyMap<string, ListenerCard>;
  streamHealth: ReadonlyMap<string, CardStreamHealth>;
  collection: LibraryShow | "quarantined";
  kind: string;
  minStars: number;
  sort: LibrarySort;
  ascending: boolean;
  seed: number;
  scanned: ReadonlySet<string> | null;
}

export function filterLibraryCards(input: LibraryFilterInput): {
  matchedTitles: Map<string, ContentTitle[]>;
  matches: LibraryCard[];
} {
  const matchedTitles = contentMatches(input.cards, input.titles, input.query);
  const searched = matchingLibraryCards(input.cards, input.query, new Set(matchedTitles.keys()));
  const shown =
    input.hasAnnotations && input.collection !== "quarantined"
      ? showCards(
          searched,
          input.annotationMap,
          input.listenerMap,
          input.collection,
          input.minStars,
        )
      : [];
  // "Has streams" uses the server's stream list; the other kinds are the card's own.
  const pool =
    input.kind === "streams" ? shown.filter((card) => input.streamHealth.has(card.id)) : shown;
  const shownKind = input.kind === "streams" ? "all" : input.kind;
  const filtered = input.scanned
    ? input.cards.filter((card) => input.scanned?.has(card.id))
    : pool.filter((card) => shownKind === "all" || card.kind === shownKind);
  return {
    matchedTitles,
    matches: orderCards(filtered, input.sort, input.ascending, input.seed),
  };
}

export function libraryViewChanged(previous: LibraryView | null, latest: LibraryView): boolean {
  if (!previous) return true;
  if (
    latest.status !== previous.status ||
    latest.synced_at !== previous.synced_at ||
    latest.cards.length !== previous.cards.length ||
    latest.quarantine_enabled !== previous.quarantine_enabled
  ) {
    return true;
  }
  if (latest.cards.some((card, i) => card.photo_url !== previous.cards[i]?.photo_url)) return true;
  return JSON.stringify(latest.quarantined) !== JSON.stringify(previous.quarantined);
}

export function mergeAnnotation(
  annotations: Annotations | null,
  value: Annotation,
): Annotations | null {
  if (!annotations) return null;
  return {
    cards: [
      ...annotations.cards.filter((item) => item.card_id !== value.card_id),
      {
        card_id: value.card_id,
        pinned: value.pinned,
        has_notes: value.notes.length > 0,
        visibility: value.visibility,
        revision: value.revision,
      },
    ],
  };
}

export function mergeAnnotationSummaries(
  annotations: Annotations | null,
  value: Annotations,
): Annotations {
  const changed = new Set(value.cards.map((item) => item.card_id));
  return {
    cards: [
      ...(annotations?.cards ?? []).filter((item) => !changed.has(item.card_id)),
      ...value.cards,
    ],
  };
}

export function replaceLibraryCard(
  report: LibraryView | null,
  next: LibraryCard,
): LibraryView | null {
  if (!report) return null;
  return {
    ...report,
    cards: report.cards.map((c) => (c.id === next.id ? next : c)),
  };
}
