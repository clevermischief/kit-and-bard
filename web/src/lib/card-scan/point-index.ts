import type { Anchors } from "./keypoints";
import type { Pair } from "./align";

export interface Print {
  ids: string[];
  // The cover picture's address, when the fingerprint is kept on this device.
  key?: string;
  anchors: Anchors;
  // Grey picture of the whole cover, compared tile by tile once a placement is known.
  grid: Int16Array;
}
function pop(n: number) {
  n -= (n >>> 1) & 0x55555555;
  n = (n & 0x33333333) + ((n >>> 2) & 0x33333333);
  return (((n + (n >>> 4)) & 0x0f0f0f0f) * 0x01010101) >>> 24;
}
const bands = 8,
  slots = 8192,
  // Numbers kept for each reference point in a slot: the point, and three more
  // words of its descriptor to compare before the descriptor itself is fetched.
  ENTRY = 4;
function bucket(bits: Uint32Array, i: number, band: number) {
  const word = bits[i * 8 + band] ?? 0;
  return band * slots + ((word >>> (band % 2 ? 16 : 0)) & (slots - 1));
}
// The descriptor words stored beside a band's entries. None is the word the band is keyed on.
const checkWord = (band: number, n: number) => (band + 1 + 2 * n) % 8;
// Stops counting once the two descriptors are further apart than `limit`.
function distance(a: Uint32Array, i: number, b: Uint32Array, j: number, limit: number) {
  let d = 0;
  for (let k = 0; k < 8 && d <= limit; k++) d += pop((a[i * 8 + k] ?? 0) ^ (b[j * 8 + k] ?? 0));
  return d;
}

// Every cover's points in one run of memory. `starts` gives where each slot's
// entries begin; a slot's entries sit next to each other, so reading them does
// not jump around memory. That matters on a phone, where the first layout (one
// linked list per slot through separate per-cover arrays) took ten times as long
// as on a desktop for the same photo.
export interface PointIndex {
  starts: Int32Array;
  entries: Uint32Array;
  bits: Uint32Array;
  // The cover each point belongs to, and its number within that cover.
  cover: Uint16Array;
  local: Uint16Array;
}
// Shortlist reference points by exact lookups on eight 13-bit slices of the
// descriptor, then verify by Hamming distance. This is bit-sampling locality
// sensitive hashing (Indyk & Motwani, 1998, https://doi.org/10.1145/276698.276876).
// It has no recall guarantee: multi-index hashing (Norouzi, Punjani & Fleet, 2012,
// https://doi.org/10.1109/CVPR.2012.6248043) would also probe neighbouring
// buckets. On real card photos the loss was small.
// The slice widths and the distance gate are project heuristics.
export function buckets(prints: Print[]): PointIndex {
  const total = prints.reduce((sum, print) => sum + print.anchors.x.length, 0);
  const bits = new Uint32Array(total * 8),
    cover = new Uint16Array(total),
    local = new Uint16Array(total),
    starts = new Int32Array(bands * slots + 1);
  let at = 0;
  prints.forEach(({ anchors }, r) => {
    bits.set(anchors.bits.subarray(0, anchors.x.length * 8), at * 8);
    for (let p = 0; p < anchors.x.length; p++, at++) {
      cover[at] = r;
      local[at] = p;
      for (let band = 0; band < bands; band++)
        starts[bucket(bits, at, band) + 1] = (starts[bucket(bits, at, band) + 1] ?? 0) + 1;
    }
  });
  for (let slot = 0; slot < bands * slots; slot++)
    starts[slot + 1] = (starts[slot + 1] ?? 0) + (starts[slot] ?? 0);
  const entries = new Uint32Array(total * bands * ENTRY),
    filled = starts.slice(0, bands * slots);
  for (let point = 0; point < total; point++)
    for (let band = 0; band < bands; band++) {
      const slot = bucket(bits, point, band),
        entry = ENTRY * (filled[slot] ?? 0);
      filled[slot] = (filled[slot] ?? 0) + 1;
      entries[entry] = point;
      for (let n = 0; n < 3; n++)
        entries[entry + 1 + n] = bits[point * 8 + checkWord(band, n)] ?? 0;
    }
  return { starts, entries, bits, cover, local };
}
// Bits two descriptors may differ by and still count as the same printed detail.
// On household photos true matches sat near 30 to 40 of 256 bits and nine in ten
// candidates above 50 were chance.
export const GATE = 54;
// Two descriptors within `gate` of 256 bits differ in about three eighths of that
// over the 96 stored bits. With this allowance, on recorded phone frames 9,996 in
// 10,000 matches within the gate still passed, and six in seven chance candidates
// were turned away without fetching their descriptors.
function checkLimit(gate: number) {
  const share = gate / 256;
  return Math.floor(96 * share + 2.5 * Math.sqrt(96 * share * (1 - share)));
}

interface Nearest {
  error: Uint8Array;
  point: Uint16Array;
  covers: number[];
}
interface Search {
  index: PointIndex;
  gate: number;
  check: number;
}
// Compare photo point `i` with one reference point, and keep it when it is the
// closest of its cover so far.
function weigh(probe: Anchors, i: number, point: number, { index, gate }: Search, found: Nearest) {
  const r = index.cover[point] ?? 0,
    prior = found.error[r] ?? 255,
    error = distance(probe.bits, i, index.bits, point, Math.min(gate, prior - 1));
  if (error > gate || error >= prior) return;
  if (prior === 255) found.covers.push(r);
  found.error[r] = error;
  found.point[r] = index.local[point] ?? 0;
}
// The closest point of each cover to photo point `i`, within the gate.
function nearest(probe: Anchors, i: number, search: Search, found: Nearest) {
  const { starts, entries } = search.index,
    word = (band: number, n: number) => probe.bits[i * 8 + checkWord(band, n)] ?? 0;
  found.covers.length = 0;
  for (let band = 0; band < bands; band++) {
    const slot = bucket(probe.bits, i, band),
      first = word(band, 0),
      second = word(band, 1),
      third = word(band, 2);
    for (
      let entry = ENTRY * (starts[slot] ?? 0), end = ENTRY * (starts[slot + 1] ?? 0);
      entry < end;
      entry += ENTRY
    ) {
      const apart =
        pop(first ^ (entries[entry + 1] ?? 0)) +
        pop(second ^ (entries[entry + 2] ?? 0)) +
        pop(third ^ (entries[entry + 3] ?? 0));
      if (apart <= search.check) weigh(probe, i, entries[entry] ?? 0, search, found);
    }
  }
}

// Match every photo point to the covers. Every match also predicts the cover's
// centre from the two points' orientations and sizes, so matches from one
// printed card agree with each other (placements.ts).
export function collectVotes(levels: Anchors[], prints: Print[], index: PointIndex, gate = GATE) {
  const votes = new Map<number, Pair[]>();
  const found: Nearest = {
    error: new Uint8Array(prints.length).fill(255),
    point: new Uint16Array(prints.length),
    covers: [],
  };
  const search: Search = { index, gate, check: checkLimit(gate) };
  for (const probe of levels)
    for (let i = 0; i < probe.x.length; i++) {
      nearest(probe, i, search, found);
      for (const r of found.covers) {
        const pair = vote(probe, i, prints[r]?.anchors, found.point[r] ?? 0, found.error[r] ?? 255);
        found.error[r] = 255;
        if (!pair) continue;
        const pairs = votes.get(r);
        if (pairs) pairs.push(pair);
        else votes.set(r, [pair]);
      }
    }
  return votes;
}
function vote(
  probe: Anchors,
  i: number,
  ref: Anchors | undefined,
  point: number,
  error: number,
): Pair | null {
  if (!ref) return null;
  const u = probe.x[i] ?? 0,
    v = probe.y[i] ?? 0,
    x = ref.x[point] ?? 0,
    y = ref.y[point] ?? 0;
  const size = (probe.unit[i] ?? 1) / (ref.unit[point] ?? 1),
    turn = (probe.angle[i] ?? 0) - (ref.angle[point] ?? 0);
  const dx = size * (ref.width / 2 - x),
    dy = size * (ref.height / 2 - y),
    cos = Math.cos(turn),
    sin = Math.sin(turn);
  return { x, y, u, v, cu: u + dx * cos - dy * sin, cv: v + dx * sin + dy * cos, error };
}
