// The Library opens on the view last used in this browser: which cards, the kind, the
// rating floor and the order. The search box is not kept, and a shuffle draws a new seed on
// every visit. Losing this memory only means opening on All, A-Z.
import { parseCardSort } from "./card-order";
import type { LibrarySort } from "./library";
import type { LibraryShow } from "./library-views";
import { isFavouriteView, MAX_STARS } from "./listeners";

export interface LibraryPrefs {
  kind: string;
  sort: LibrarySort;
  ascending: boolean;
  collection: LibraryShow;
  minStars: number;
}

export const DEFAULT_LIBRARY_PREFS: LibraryPrefs = {
  kind: "all",
  sort: "title",
  ascending: true,
  collection: "library",
  minStars: 0,
};
const KEY = "kb-library-view";
const KINDS = ["all", "official", "myo", "other", "streams"];
const COLLECTIONS = ["library", "pinned", "archived", "all"];

function oneOf(value: unknown, allowed: readonly string[]): value is string {
  return typeof value === "string" && allowed.includes(value);
}

function validPrefs(row: Record<string, unknown>): boolean {
  const { kind, sort, ascending, collection, minStars } = row;
  const shown =
    typeof collection === "string" &&
    (COLLECTIONS.includes(collection) || isFavouriteView(collection));
  const stars =
    typeof minStars === "number" &&
    Number.isInteger(minStars) &&
    minStars >= 0 &&
    minStars <= MAX_STARS;
  return (
    oneOf(kind, KINDS) &&
    parseCardSort(sort) !== null &&
    typeof ascending === "boolean" &&
    shown &&
    stars
  );
}

export function decodeLibraryPrefs(raw: string | null): LibraryPrefs {
  if (!raw || raw.length > 512) return { ...DEFAULT_LIBRARY_PREFS };
  try {
    const value: unknown = JSON.parse(raw);
    if (
      typeof value !== "object" ||
      value === null ||
      !validPrefs(value as Record<string, unknown>)
    )
      return { ...DEFAULT_LIBRARY_PREFS };
    const row = value as LibraryPrefs;
    return {
      kind: row.kind,
      sort: parseCardSort(row.sort) ?? "title",
      ascending: row.ascending,
      collection: row.collection,
      minStars: row.minStars,
    };
  } catch {
    return { ...DEFAULT_LIBRARY_PREFS };
  }
}

export function loadLibraryPrefs(storage: Pick<Storage, "getItem"> | undefined): LibraryPrefs {
  try {
    return decodeLibraryPrefs(storage?.getItem(KEY) ?? null);
  } catch {
    return { ...DEFAULT_LIBRARY_PREFS };
  }
}

export function saveLibraryPrefs(
  storage: Pick<Storage, "setItem"> | undefined,
  prefs: LibraryPrefs,
): void {
  try {
    storage?.setItem(KEY, JSON.stringify(prefs));
  } catch {
    /* Not remembered. */
  }
}
