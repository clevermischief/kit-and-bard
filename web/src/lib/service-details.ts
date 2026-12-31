// Filling in a card's title, description and cover from a connected title, apart from
// the page: what is offered and what is ticked to begin with.
import type { ServiceItem } from "./api/types.gen";

// DetailChoice says for each detail whether the parent wants it, or whether the card has it.
export interface DetailChoice {
  title: boolean;
  description: boolean;
  cover: boolean;
}

// CardDetails is what the parent chose to take. The description may still be on its way
// from the service; "" means it gave none. cover is the picture's address on this server.
export interface CardDetails {
  title?: string;
  description?: Promise<string>;
  cover?: string;
}

// DetailsTarget is the card the details go to: what it already has of its own, whether it is
// a new card with no chapters yet, and whether it edits a published card.
export interface DetailsTarget {
  has: DetailChoice;
  fresh: boolean;
  editing: boolean;
  onuse: (details: CardDetails, item: ServiceItem) => void;
}

// asksDetails: the first title of a new card, any title while editing a card and every
// audiobook offer their details. Another song for a card of songs goes straight in.
export function asksDetails(item: ServiceItem, target: DetailsTarget | undefined): boolean {
  return target !== undefined && (target.fresh || target.editing || item.kind === "audiobook");
}

// firstDetails is what is ticked to begin with: whatever a new card does not have yet. A
// card with chapters, or one being edited, changes only where the parent ticks.
export function firstDetails(item: ServiceItem, target: DetailsTarget | undefined): DetailChoice {
  const empty = (has: boolean) => target !== undefined && target.fresh && !has;
  return {
    title: empty(target?.has.title ?? true),
    description: empty(target?.has.description ?? true),
    cover: item.cover_url !== "" && empty(target?.has.cover ?? true),
  };
}

// chosenDetails is what the ticks take from the title.
export function chosenDetails(
  item: ServiceItem,
  want: DetailChoice,
  description: Promise<string>,
): CardDetails {
  return {
    ...(want.title ? { title: item.title } : {}),
    ...(want.description ? { description } : {}),
    ...(want.cover && item.cover_url ? { cover: item.cover_url } : {}),
  };
}
