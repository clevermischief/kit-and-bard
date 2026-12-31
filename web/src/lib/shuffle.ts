// A shuffled order that holds still. One random seed, drawn from the browser's secure
// generator, ranks every card by a hash of the seed and the card's ID, so the order survives
// scrolling, searching and filtering until a new seed is drawn.

export type RandomSource = (values: Uint32Array<ArrayBuffer>) => Uint32Array<ArrayBuffer>;

export const browserRandom: RandomSource = (values) => globalThis.crypto.getRandomValues(values);

export function newSeed(random: RandomSource = browserRandom): number {
  return random(new Uint32Array(1))[0] ?? 0;
}

// rank is a 32-bit FNV-1a hash of the ID, mixed with the seed and finished like murmur3.
export function rank(seed: number, id: string): number {
  let hash = (0x811c9dc5 ^ seed) >>> 0;
  for (let index = 0; index < id.length; index++) {
    hash = Math.imul(hash ^ id.charCodeAt(index), 0x01000193) >>> 0;
  }
  hash = Math.imul(hash ^ (hash >>> 16), 0x85ebca6b) >>> 0;
  hash = Math.imul(hash ^ (hash >>> 13), 0xc2b2ae35) >>> 0;
  return (hash ^ (hash >>> 16)) >>> 0;
}

export function shuffled<T extends { id: string }>(items: readonly T[], seed: number): T[] {
  const ranks = new Map(items.map((item) => [item.id, rank(seed, item.id)]));
  return [...items].sort(
    (a, b) => (ranks.get(a.id) ?? 0) - (ranks.get(b.id) ?? 0) || a.id.localeCompare(b.id),
  );
}

// randomIndex picks a whole number below limit without the bias of a plain remainder.
export function randomIndex(limit: number, random: RandomSource = browserRandom): number {
  if (!Number.isSafeInteger(limit) || limit < 1 || limit > 0x100000000)
    throw new RangeError("limit");
  const ceiling = 0x100000000 - (0x100000000 % limit);
  for (;;) {
    const value = newSeed(random);
    if (value < ceiling) return value % limit;
  }
}
