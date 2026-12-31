// Chapter / track boundaries come from the published metadata in each edition.
interface Span {
  title: string;
  start: number;
  end: number;
}
export interface BoundaryMatch {
  left: string[];
  right: string[];
  start: number;
  end: number;
}
function obj(o: unknown): Record<string, unknown> | undefined {
  return o !== null && typeof o === "object" && !Array.isArray(o)
    ? (o as Record<string, unknown>)
    : undefined;
}
function trackTitle(t: Record<string, unknown>, ch: Record<string, unknown> | undefined): string {
  return String(t["title"] || ch?.["title"] || t["key"] || "");
}
function spans(doc: Record<string, unknown>): Span[] {
  const chapters = obj(doc["content"])?.["chapters"];
  if (!Array.isArray(chapters)) return [];
  let end = 0;
  const rows: Span[] = [];
  for (const raw of chapters) {
    const ch = obj(raw),
      tracks = ch?.["tracks"];
    if (!Array.isArray(tracks)) return [];
    for (const item of tracks) {
      const t = obj(item),
        duration = t?.["duration"];
      if (!t || t["type"] === "stream" || typeof duration !== "number" || duration <= 0) return [];
      const start = end;
      end += duration;
      rows.push({ title: trackTitle(t, ch), start, end });
    }
  }
  return rows;
}
// Report only one-to-many intervals enclosed by common time boundaries. These are
// review hints. Equal running time cannot establish that two recordings are identical.
export function recordingBoundaries(
  before: Record<string, unknown>,
  after: Record<string, unknown>,
): BoundaryMatch[] {
  const a = spans(before),
    b = spans(after),
    matches: BoundaryMatch[] = [];
  let i = 0,
    j = 0,
    left = 0,
    right = 0;
  while (i < a.length && j < b.length) {
    const x = a[i],
      y = b[j],
      start = a[left]?.start;
    if (!x || !y || start === undefined) break;
    const delta = x.end - y.end;
    if (Math.abs(delta) > 0.5) {
      if (delta < 0) i++;
      else j++;
      continue;
    }
    if ((i === left) !== (j === right)) {
      matches.push({
        left: a.slice(left, i + 1).map((v) => v.title),
        right: b.slice(right, j + 1).map((v) => v.title),
        start,
        end: x.end,
      });
    }
    left = ++i;
    right = ++j;
  }
  return matches;
}
