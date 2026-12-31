// The logic of picking a title from a connected service, apart from the page: which
// titles the chips and the search leave, whether to ask who a title is for, and what goes
// into the draft. Browsing only reads lists; no stream is fetched or played until the title
// is in the draft, where the usual stream check runs.
import type { ServiceItem, ServiceItems, ServiceSource, ServiceStream } from "./api/types.gen";
import { SERVICE_KINDS } from "./connected-services";
import { orderCards } from "./card-order";
import { matchesSearch, searchTerms } from "./library";

// PAGE is how many rows the list shows before "Show more": a long catalog stays quick.
export const PAGE = 60;

// ANYONE is the last answer to "Who is this for?": no listener is sent, and the service
// decides who is listening each time a player plays the address.
export const ANYONE = "";

export interface PickerFilter {
  source: string; // a source's id, or "" for all
  kind: string; // a kind, or "" for all
  query: string;
}

// sourceChips are the sources to offer: each the service names, as it names them. One
// source or none needs no choice.
export function sourceChips(sources: ServiceSource[]): ServiceSource[] {
  return sources.length > 1 ? sources : [];
}

// kindChips are the kinds to offer: those the listed titles have, in the profile's order.
// A list of one kind needs no choice.
export function kindChips(items: ServiceItem[]): string[] {
  const found = new Set(items.map((item) => item.kind));
  const kinds = SERVICE_KINDS.filter((kind) => found.has(kind));
  return kinds.length > 1 ? kinds : [];
}

// The orders the list can be in: by when the household added a title, or by its name.
export type ItemSort = "newest" | "oldest" | "az" | "za";

// sortChoices are the orders to offer. A list where no title says when it was added cannot be
// put in that order, so only the names are left.
export function sortChoices(items: ServiceItem[]): ItemSort[] {
  return items.some((item) => item.added_at > 0) ? ["newest", "oldest", "az", "za"] : ["az", "za"];
}

// sortItems puts titles in the chosen order, newest first until the parent chooses, or by name
// when the list cannot be in that order. Names are filed as the Library files them. A title
// that does not say when it was added comes last, by name, whichever end comes first.
export function sortItems(items: ServiceItem[], sort: ItemSort): ServiceItem[] {
  const named = orderCards(
    items.map((item) => ({ id: item.id, title: item.title, item })),
    "title",
    sort !== "za",
  ).map((entry) => entry.item);
  if (sort === "az" || sort === "za") return named;
  return named.sort((a, b) => {
    if (a.added_at === 0 || b.added_at === 0)
      return Number(a.added_at === 0) - Number(b.added_at === 0);
    return sort === "newest" ? b.added_at - a.added_at : a.added_at - b.added_at;
  });
}

// filterItems keeps the titles of the chosen source and kind whose title, series, authors or
// narrators match the search, as Library matches: accents ignored, one small typo allowed.
export function filterItems(items: ServiceItem[], filter: PickerFilter): ServiceItem[] {
  const terms = searchTerms(filter.query);
  return items.filter(
    (item) =>
      (filter.source === "" || item.source === filter.source) &&
      (filter.kind === "" || item.kind === filter.kind) &&
      (terms.length === 0 ||
        matchesSearch(
          [item.title, item.series, ...item.authors, ...item.narrators].join(" "),
          terms,
        )),
  );
}

// listFor says where one source's titles come from: the whole list when all of it was read,
// or a list asked of the service for that source when the whole one was cut short.
export function listFor(all: ServiceItems, source: string): "whole" | "source" {
  return source !== "" && all.truncated ? "source" : "whole";
}

// asksListener: "Who is this for?" is asked of every title that lists a listener. One
// listener is asked about too: a service may not know whose a card is when none is sent,
// and the parent sees whose listening the card will follow.
export function asksListener(item: ServiceItem): boolean {
  return item.listeners.length >= 1;
}

// firstChoice is the answer already chosen when the question opens: the first listener.
export function firstChoice(item: ServiceItem): string {
  return asksListener(item) ? (item.listeners[0]?.id ?? ANYONE) : ANYONE;
}

// listenerToSend is the listener a title's address is asked for: the one chosen, when the
// question was asked and the answer is one of the title's listeners; otherwise none.
export function listenerToSend(item: ServiceItem, chosen: string): string {
  return asksListener(item) && item.listeners.some((listener) => listener.id === chosen)
    ? chosen
    : ANYONE;
}

// WHOLE and EACH are the two ways a title's addresses can be asked for: one for the whole
// title, or one for each chapter or track (the contract's "per_part").
export const WHOLE = "single";
export const EACH = "per_part";

// offersParts: "One track or one for each chapter?" is asked only of a title that offers both.
export function offersParts(item: ServiceItem): boolean {
  return item.layouts.includes(WHOLE) && item.layouts.includes(EACH);
}

// asksFirst: a picked title opens a question before it is added when there is anything to ask.
export function asksFirst(item: ServiceItem): boolean {
  return asksListener(item) || offersParts(item);
}

// layoutFor is the layout a title's addresses are asked for: the one chosen, when the title
// offers it; otherwise one address for the whole title when the title offers that, and one
// for each part only when that is all it offers.
export function layoutFor(item: ServiceItem, chosen: string = WHOLE): string {
  if (item.layouts.includes(chosen)) return chosen;
  return item.layouts.includes(WHOLE) ? WHOLE : (item.layouts[0] ?? WHOLE);
}

export interface PickedStream {
  title: string;
  url: string;
  format: string;
}

// pickedStreams is what goes into the draft for a picked title: each address with its
// title, or the title's own when the service gave the address none, cut to the longest a
// card allows.
export function pickedStreams(
  item: ServiceItem,
  streams: ServiceStream[],
  titleMax: number,
): PickedStream[] {
  return streams.map((stream) => ({
    title: [...(stream.title.trim() || item.title)].slice(0, titleMax).join(""),
    url: stream.url,
    format: stream.format,
  }));
}
