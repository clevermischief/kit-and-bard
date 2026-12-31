import type { LibraryCard } from "../api/types.gen";
import type { ScanRow } from "./review";

// The scan review in three sections: cards the scanner matched, cards
// that look like more than one library card and need a tap to say which, and
// cards that match nothing in the library.
export interface ReviewGroups {
  matched: { row: ScanRow; card: LibraryCard }[];
  check: { row: ScanRow; choices: LibraryCard[] }[];
  unknown: ScanRow[];
}

// At most this many covers are offered for one card.
const CHOICES = 4;

export function reviewGroups(
  rows: readonly ScanRow[],
  cards: readonly LibraryCard[],
): ReviewGroups {
  const byID = new Map(cards.map((card) => [card.id, card]));
  const groups: ReviewGroups = { matched: [], check: [], unknown: [] };
  for (const row of rows) {
    const card = byID.get(row.cardID) ?? byID.get(row.suggestion);
    if (card) {
      groups.matched.push({ row, card });
      continue;
    }
    const choices = row.alternatives.flatMap((id) => byID.get(id) ?? []).slice(0, CHOICES);
    if (choices.length) groups.check.push({ row, choices });
    else groups.unknown.push(row);
  }
  return groups;
}
