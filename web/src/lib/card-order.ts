// The order cards are shown in, shared by the Library and the jukebox page, so a
// change to one is a change to both. Shuffle is a seeded order that holds still while
// scrolling (shuffle.ts); the others sort by a field, with unknown values always last.
// A to Z files a title the way a shelf would: "The Boxcar Children" under B, and a
// numbered series together in its own order.
import { shuffled } from "./shuffle";

export type CardSort = "title" | "added_at" | "changed_at" | "played_at" | "duration" | "shuffle";
export type OrderedSort = Exclude<CardSort, "shuffle">;
export const CARD_SORTS: readonly CardSort[] = [
  "title",
  "added_at",
  "changed_at",
  "played_at",
  "duration",
  "shuffle",
];

/** What a sort reads of a card. A field a card does not have counts as unknown. */
export type SortableCard = {
  id: string;
  title: string;
  series?: string;
  shelf_position?: number;
} & { [K in Exclude<OrderedSort, "title">]?: number | null };

/** Reads a remembered sort, accepting the old shuffle name ("random"). */
export function parseCardSort(value: unknown): CardSort | null {
  if (value === "random") return "shuffle";
  return CARD_SORTS.find((sort) => sort === value) ?? null;
}

/**
 * A title as it is filed: without a leading The, A or An, leading quotes or marks, or ®, ™
 * and ©, and with dashes, colons and slashes read as spaces, so "5-Minute" and "5 Minute"
 * sit together. A title that is only "The" stays as it is.
 */
export function titleSortKey(title: string): string {
  const plain = title
    .replace(/[®™©]/g, "")
    .normalize("NFKD")
    .replace(/\p{M}/gu, "")
    .replace(/^[^\p{L}\p{N}]+/u, "");
  const bare = plain.replace(/^(?:the|a|an)\s+/i, "");
  return (bare || plain)
    .replace(/[-‐‑–—_:/]+/g, " ")
    .replace(/\s+/g, " ")
    .trim();
}

// A number in a series: Book 3, Season 2, Volume 4, Part 1, Episode 5, No. 6 or #1.
const NUMBERED = String.raw`(?:\b(?:book|season|series|volume|vol\.?|part|episode|number|no\.)\s*|#\s*)(\d{1,4})`;
// "The Horse and His Boy (Chronicles of Narnia Book 3)": the series is in the brackets.
const IN_BRACKETS = new RegExp(String.raw`^(.*?)\s*\(([^()]*?)\s*${NUMBERED}\)\s*$`, "iu");
// "The Book of Arralan Season 2: The Prism", "Nancy Drew Diaries #1: Curse of the Arctic Star".
const IN_TITLE = new RegExp(String.raw`^(.*?)[\s,:–—-]*${NUMBERED}\b[\s:.,–—-]*(.*)$`, "iu");

/**
 * The key A to Z sorts a card by. A numbered title is filed under its series, in number
 * order: the series' name from the title, or the card's series when the title starts with
 * the number. Anything else, including a set of unnumbered cards, is filed by its own title.
 */
export function cardSortKey(card: { title: string; series?: string }): string {
  const bracketed = IN_BRACKETS.exec(card.title);
  const inline = bracketed ? null : IN_TITLE.exec(card.title);
  const [name, number, rest] = bracketed
    ? [bracketed[2], bracketed[3], bracketed[1]]
    : inline
      ? [inline[1], inline[2], inline[3]]
      : ["", "", ""];
  const series = titleSortKey(name ?? "") || titleSortKey(card.series ?? "");
  if (!number || !series) return titleSortKey(card.title);
  return `${series} ${number} ${titleSortKey(rest ?? "")}`.trim();
}

let shared: Intl.Collator | null = null;
function collator(): Intl.Collator {
  shared ??= new Intl.Collator("en", { numeric: true, sensitivity: "base" });
  return shared;
}

export function orderCards<T extends SortableCard>(
  cards: readonly T[],
  sort: CardSort,
  ascending: boolean,
  seed = 0,
): T[] {
  const ranked = cards.every((card) => card.shelf_position !== undefined);
  // Older responses omit positions. Use one comparator across the entire list.
  const keys = new Map((ranked ? [] : cards).map((card) => [card.id, cardSortKey(card)]));
  const filed = (a: T, b: T) => {
    if (ranked) return (a.shelf_position ?? 0) - (b.shelf_position ?? 0);
    const words = collator();
    return (
      words.compare(keys.get(a.id) ?? "", keys.get(b.id) ?? "") ||
      words.compare(a.title, b.title) ||
      (a.id < b.id ? -1 : Number(a.id > b.id))
    );
  };
  const alphabetical = (a: T, b: T) => filed(a, b) * (ascending || sort === "shuffle" ? 1 : -1);
  if (sort === "shuffle") return shuffled([...cards].sort(alphabetical), seed);
  return [...cards].sort((a, b) => {
    if (sort === "title") return alphabetical(a, b);
    const left = a[sort] ?? null,
      right = b[sort] ?? null;
    // Unknown dates/durations always come last, in either direction.
    if (left === null || right === null)
      return left === right ? alphabetical(a, b) : left === null ? 1 : -1;
    const order = left - right;
    return (ascending ? order : -order) || alphabetical(a, b);
  });
}

export function shelfPosition(value: unknown): { shelf_position?: number } {
  if (value === undefined) return {};
  if (typeof value !== "number" || !Number.isSafeInteger(value) || value < 1)
    throw new Error("invalid_response");
  return { shelf_position: value };
}
