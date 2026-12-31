import type { AnnotationSummary, LibraryCard } from "./api/types.gen";
import { describe, expect, it } from "vitest";
import { decodeAnnotation, decodeAnnotations, filterLibraryCards } from "./card-annotations";
describe("household pins and notes", () => {
  const base = {
    card_id: "A",
    visibility: "library",
    pinned: true,
    notes: "Caf\u00e9 \u{1f319}\n<script>literal</script>",
    revision: 1,
  };
  it("preserves plain text and nullable-free versions", () => {
    expect(decodeAnnotation(base)).toEqual(base);
    expect(decodeAnnotation({ ...base, pinned: false, notes: "", revision: 0 }).revision).toBe(0);
    expect(decodeAnnotation({ ...base, notes: "\u{1f319}".repeat(2000) }).notes).toHaveLength(4000);
  });
  it("rejects invalid IDs, notes, types and unsafe revisions", () => {
    for (const patch of [
      { visibility: "wrong" },
      { visibility: null },
      { card_id: "../secret" },
      { pinned: 1 },
      { notes: null },
      { notes: "bad\x00" },
      { notes: "x".repeat(4001) },
      { notes: "\ud800" },
      { revision: -1 },
      { revision: 1.5 },
      { revision: 2 ** 53 },
    ])
      expect(() => decodeAnnotation({ ...base, ...patch })).toThrow();
  });
  it("decodes summaries and rejects duplicate or malformed cards", () => {
    const summary = {
      card_id: "A",
      revision: 1,
      visibility: "library",
      pinned: true,
      has_notes: true,
    };
    expect(decodeAnnotations({ cards: [summary] })).toEqual({ cards: [summary] });
    for (const cards of [
      [summary, summary],
      [{ ...summary, visibility: "wrong" }],
      [{ ...summary, pinned: "yes" }],
      [{ ...summary, has_notes: null }],
      null,
    ])
      expect(() => decodeAnnotations({ cards })).toThrow();
  });
});

describe("library locations", () => {
  it("excludes archived cards from normal and pinned views and makes them recoverable", () => {
    const cards: LibraryCard[] = ["A", "B", "C", "D"].map((id) => ({
      id,
      title: id,
      kind: "myo",
      cover_url: "",
      author: "",
      series: "",
      description: "",
      duration: null,
      added_at: null,
      changed_at: null,
      played_at: null,
    }));
    const summaries: AnnotationSummary[] = [
      { card_id: "A", revision: 1, visibility: "archived", pinned: true, has_notes: true },
      { card_id: "B", revision: 1, visibility: "archived", pinned: true, has_notes: true },
      { card_id: "C", revision: 1, visibility: "library", pinned: true, has_notes: false },
    ];
    const index = new Map(summaries.map((item) => [item.card_id, item]));
    const ids = (view: "library" | "pinned" | "archived" | "all") =>
      filterLibraryCards(cards, index, view).map((card) => card.id);
    expect(ids("library")).toEqual(["C", "D"]);
    expect(ids("pinned")).toEqual(["C"]);
    expect(ids("archived")).toEqual(["A", "B"]);
    expect(ids("all")).toEqual(["A", "B", "C", "D"]);
    index.set("A", {
      card_id: "A",
      revision: 2,
      pinned: true,
      has_notes: true,
      visibility: "library",
    });
    expect(ids("pinned")).toEqual(["A", "C"]);
  });
});
