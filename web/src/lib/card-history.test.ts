import { describe, expect, it } from "vitest";
import type { BuilderLibraryCard } from "./api/types.gen";
import { orderedCards } from "./card-history";
import { recordingBoundaries } from "./recording-layout";

function card(
  id: string,
  changed: number,
  overrides: Partial<BuilderLibraryCard> = {},
): BuilderLibraryCard {
  return {
    id,
    title: id,
    editable: true,
    archived: false,
    changed_at: changed,
    updated_at: 0,
    cover_url: "",
    made_here: false,
    has_draft: false,
    external_changes: false,
    revision_count: 1,
    can_undo: false,
    chapters: 0,
    tracks: [],
    bytes: 0,
    seconds: 0,
    ...overrides,
  };
}
describe("Change a card", () => {
  const cards = [
    card("A", 1),
    card("B", 3, { revision_count: 2, has_draft: true }),
    card("C", 9, { archived: true, editable: false }),
    card("Feed", 7, { editable: false }),
  ];
  it("shows recently changed editable cards first, and exposes removed cards separately", () => {
    expect(orderedCards(cards, "editable", "changed").map((c) => c.id)).toEqual(["B", "A"]);
    expect(orderedCards(cards, "archived", "changed").map((c) => c.id)).toEqual(["C"]);
    expect(orderedCards(cards, "draft", "title").map((c) => c.id)).toEqual(["B"]);
    expect(cards.map((c) => c.id)).toEqual(["A", "B", "C", "Feed"]);
  });
  it("compares split tracks only where their timing boundaries coincide", () => {
    const doc = (...seconds: number[]) => ({
      content: {
        chapters: [{ tracks: seconds.map((duration, i) => ({ duration, title: String(i + 1) })) }],
      },
    });
    expect(recordingBoundaries(doc(30, 40), doc(10, 20, 40))).toEqual([
      { start: 0, end: 30, left: ["1"], right: ["1", "2"] },
    ]);
    expect(recordingBoundaries(doc(30, 40), doc(15, 26, 38))).toEqual([]);
    expect(recordingBoundaries(doc(30), doc(0, 30))).toEqual([]);
  });
});
