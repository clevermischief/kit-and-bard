import { describe, expect, it } from "vitest";
import type { LibraryCard } from "../api/types.gen";
import type { ScanRow } from "./review";
import { reviewGroups } from "./review-groups";

const card = (id: string): LibraryCard => ({
  id,
  title: "Invented " + id,
  cover_url: "",
  author: "",
  series: "",
  description: "",
  kind: "official",
  duration: null,
  added_at: null,
  changed_at: null,
  played_at: null,
});
const cards = ["a", "b", "c", "d", "e", "f"].map(card);
let key = 0;
const row = (fields: Partial<ScanRow>): ScanRow => ({
  key: ++key,
  fingerprint: "",
  crop: "",
  title: "",
  author: "",
  cardID: "",
  suggestion: "",
  quantity: 1,
  product: "",
  alternatives: [],
  ...fields,
});

describe("scan review sections", () => {
  it("puts identified and suggested cards under Matched, look-alikes under Check these and the rest under Not in your library", () => {
    const groups = reviewGroups(
      [
        row({ cardID: "a" }),
        row({ suggestion: "b" }),
        row({ alternatives: ["c", "d"] }),
        row({ title: "Read from the card" }),
      ],
      cards,
    );
    expect(groups.matched.map((item) => item.card.id)).toEqual(["a", "b"]);
    expect(groups.check.map((item) => item.choices.map((c) => c.id))).toEqual([["c", "d"]]);
    expect(groups.unknown.map((item) => item.title)).toEqual(["Read from the card"]);
  });
  it("offers at most four covers, and only cards still in the library", () => {
    const groups = reviewGroups(
      [
        row({ alternatives: ["gone", "a", "b", "c", "d", "e"] }),
        row({ alternatives: ["gone"] }),
        row({ cardID: "gone" }),
      ],
      cards,
    );
    expect(groups.check[0]?.choices.map((c) => c.id)).toEqual(["a", "b", "c", "d"]);
    expect(groups.unknown).toHaveLength(2);
  });
});
