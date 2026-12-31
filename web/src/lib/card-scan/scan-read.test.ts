import { expect, it } from "vitest";
import type { LibraryCard } from "../api/types.gen";
import { readFace } from "./scan-read";

function card(id: string): LibraryCard {
  return {
    id,
    title: "Title " + id,
    author: "Author " + id,
    series: "",
    description: "",
    kind: "official",
    cover_url: "/api/v1/artwork/" + "a".repeat(64) + "/tile1",
    duration: null,
    added_at: null,
    changed_at: null,
    played_at: null,
  };
}
const cards = [card("a"), card("b"), card("c")];

it("returns the verified card metadata and excludes it from alternatives", () => {
  expect(readFace({ verifiedID: "a", candidates: ["a", "b", "b"] }, cards)).toEqual({
    suggestion: "a",
    title: "Title a",
    author: "Author a",
    alternatives: ["b"],
  });
});

it("leaves ambiguous and unknown faces unresolved for manual pick or NFC tap", () => {
  expect(readFace({ candidates: ["b", "c"] }, cards)).toEqual({
    suggestion: "",
    title: "",
    author: "",
    alternatives: ["b", "c"],
  });
  expect(readFace({}, cards)).toEqual({
    suggestion: "",
    title: "",
    author: "",
    alternatives: [],
  });
});
