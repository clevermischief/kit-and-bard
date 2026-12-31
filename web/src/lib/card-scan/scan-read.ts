import type { LibraryCard } from "../api/types.gen";
import type { Crop } from "./photo";

// Decide what one located face is from its artwork match: a verified library
// card, competing candidates to check, or an unresolved face for NFC/manual pick.
export function readFace(
  found: Pick<Crop, "verifiedID" | "candidates">,
  cards: readonly LibraryCard[],
) {
  const suggestion = found.verifiedID ?? "";
  const card = cards.find((c) => c.id === suggestion);
  return {
    suggestion,
    title: card?.title ?? "",
    author: card?.author ?? "",
    alternatives: [...new Set(found.candidates ?? [])]
      .filter((id) => id !== suggestion)
      .slice(0, 6),
  };
}
