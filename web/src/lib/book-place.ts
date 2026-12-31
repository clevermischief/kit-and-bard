import type { PlaceAt } from "./api/types.gen";
import { durationText } from "./format";
import { m } from "./paraglide/messages.js";

const seconds = (ms: number): string => durationText(ms / 1000, "runtime");

/** Where a connected service said its title was, as Activity shows it: the chapter and
 *  how far into it, then how far into the whole title. Empty when the service said neither. */
export function placeText(place: PlaceAt): string {
  const pieces: string[] = [];
  const chapter = place.part_title || (place.part ? m.player_chapter({ number: place.part }) : "");
  if (chapter) {
    pieces.push(
      place.part_position_ms != null
        ? m.activity_book_chapter_at({ chapter, position: seconds(place.part_position_ms) })
        : chapter,
    );
  }
  if (place.position_ms != null) {
    const position = seconds(place.position_ms);
    pieces.push(
      place.length_ms
        ? m.activity_book_whole_of({ position, length: seconds(place.length_ms) })
        : m.activity_book_whole_at({ position }),
    );
  }
  return pieces.join(" · ");
}
