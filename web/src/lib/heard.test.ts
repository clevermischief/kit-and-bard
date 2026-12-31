import { describe, expect, it } from "vitest";
import type { Listener } from "./api/types.gen";
import { decodeHeard, guess, whoListened } from "./heard";

const kids: Listener[] = [
  { id: 1, name: "Ada", colour: "", players: ["big"], revision: 1 },
  { id: 2, name: "Bo", colour: "", players: ["big", "mini"], revision: 1 },
];

describe("who listened", () => {
  it("guesses from the player's linked children until a parent says otherwise", () => {
    expect(guess(kids, "big")).toEqual([1, 2]);
    expect(guess(kids, "other")).toEqual([]);
    const session = { entries: ["a", "b"], player_id: "mini" };
    expect(whoListened(session, new Map(), kids)).toEqual({ ids: [2], guessed: true });
    expect(whoListened(session, new Map([["b", []]]), kids)).toEqual({ ids: [], guessed: false });
  });
  it("rejects malformed answers", () => {
    expect(decodeHeard({ entries: [{ entry_id: "a", listeners: [1] }] })).toEqual([
      { entry_id: "a", listeners: [1] },
    ]);
    expect(() => decodeHeard({ entries: [{ entry_id: "", listeners: [] }] })).toThrow();
    expect(() => decodeHeard({ entries: [{ entry_id: "a", listeners: [0] }] })).toThrow();
  });
});
