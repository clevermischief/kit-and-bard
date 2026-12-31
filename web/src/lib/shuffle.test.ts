import { describe, it, expect } from "vitest";
import { newSeed, randomIndex, rank, shuffled, type RandomSource } from "./shuffle";

const ids = Array.from({ length: 200 }, (_, index) => ({ id: `card${index}` }));

function fixed(...values: number[]): RandomSource {
  return (target) => {
    target[0] = values.shift() ?? 0;
    return target;
  };
}

describe("seeded shuffle", () => {
  it("keeps one order for one seed, whatever order the cards arrive in", () => {
    const first = shuffled(ids, 42).map((item) => item.id);
    expect(shuffled([...ids].reverse(), 42).map((item) => item.id)).toEqual(first);
    expect(new Set(first).size).toBe(ids.length);
  });

  it("keeps the shuffled order when cards are filtered out", () => {
    const all = shuffled(ids, 7).map((item) => item.id);
    const some = ids.filter((_, index) => index % 3 === 0);
    expect(shuffled(some, 7).map((item) => item.id)).toEqual(
      all.filter((id) => some.some((item) => item.id === id)),
    );
  });

  it("gives a different order for another seed", () => {
    const a = shuffled(ids, 1).map((item) => item.id),
      b = shuffled(ids, 2).map((item) => item.id);
    expect(a).not.toEqual(b);
    expect(a.slice(0, 10)).not.toEqual(ids.slice(0, 10).map((item) => item.id));
  });

  it("spreads cards across the order rather than keeping them near their place", () => {
    let early = 0;
    for (let seed = 0; seed < 400; seed++)
      if (
        shuffled(ids, seed)
          .slice(0, 20)
          .some((item) => item.id === "card0")
      )
        early++;
    expect(early).toBeGreaterThan(20);
    expect(early).toBeLessThan(70);
  });

  it("ranks as an unsigned 32-bit number", () => {
    expect(rank(0xffffffff, "abc")).toBeGreaterThanOrEqual(0);
    expect(rank(0xffffffff, "abc")).toBeLessThan(2 ** 32);
  });

  it("draws seeds and indexes from the given source, rejecting biased values", () => {
    expect(newSeed(fixed(123))).toBe(123);
    expect(randomIndex(3, fixed(0xffffffff, 7))).toBe(1);
    expect(() => randomIndex(0)).toThrow(RangeError);
  });
});
