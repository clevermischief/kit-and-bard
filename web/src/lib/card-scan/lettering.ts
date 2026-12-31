export interface PrintedLine {
  text: string;
  height: number;
  top: number;
  confidence: number;
}

export interface Identity {
  id: string;
  title: string;
  author?: string;
  series?: string;
}

function words(text: string): string[] {
  return (
    text
      .normalize("NFKD")
      .replace(/\p{M}/gu, "")
      .toLowerCase()
      .match(/[\p{L}\p{N}]+/gu) ?? []
  );
}

function normalized(text: string) {
  return words(text).join(" ");
}

const byline = /^(?:(?:written|story)\s+by|author\s*[:–-]|by\b)\s*(.+)$/i;
const initialName = /^(?:(?:[A-Z]\.\s*){1,3})[A-Z][a-z]{2,}$/;
const credit =
  /^(?:(?:read|narrated|illustrated|performed)\s+by|narrator\s*:|illustrator\s*:|an? audiobook\b|unabridged\b|yoto originals?$)/i;
const volume =
  /^(?:book|volume|vol\.?|part)\s+(?:\d+|[ivx]+|one|two|three|four|five|six|seven|eight|nine|ten)$/i;
const articles = new Set(["a", "an", "and", "the", "of", "in", "to", "for"]);

function near(a: string, b: string) {
  if (a === b) return true;
  if (Math.min(a.length, b.length) < 5 || Math.abs(a.length - b.length) > 1) return false;
  let i = 0,
    j = 0,
    edits = 0;
  while (i < a.length && j < b.length) {
    if (a[i] === b[j]) {
      i++;
      j++;
      continue;
    }
    if (++edits > 1) return false;
    if (a.length >= b.length) i++;
    if (b.length >= a.length) j++;
  }
  return edits + a.length - i + b.length - j <= 1;
}

function titleTokens(ref: Identity, refs: readonly Identity[], series: string[], author: string[]) {
  const title = words(ref.title).filter((w) => !articles.has(w));
  const distinctive = title.filter((w) => !series.includes(w) && !author.includes(w));
  const numberOnly =
    distinctive.length > 0 &&
    distinctive.every((w) => /^\d+$/.test(w) || w === "book" || w === "volume");
  const required = distinctive.length && !numberOnly ? distinctive : title;
  if (
    series.length &&
    !distinctive.length &&
    refs.some(
      (other) =>
        other.id !== ref.id && normalized(other.series ?? "") === normalized(ref.series ?? ""),
    )
  ) {
    return [];
  }
  if (
    !required.length ||
    !required.some((w) => w.length >= 3) ||
    required.every((w) => author.includes(w))
  )
    return [];
  return required;
}

export function textCandidate(text: string, refs: readonly Identity[]): string | null {
  const seen = new Set(words(text));
  if (!seen.size) return null;
  const ranked = refs
    .map((ref) => {
      const series = words(ref.series ?? ""),
        author = words(ref.author ?? "");
      const required = titleTokens(ref, refs, series, author);
      if (!required.length) return { id: ref.id, score: 0 };
      const matched = required.map((w) =>
        seen.has(w) ? 1 : [...seen].some((s) => near(w, s)) ? 0.85 : 0,
      );
      if (matched.includes(0) || (required.length === 1 && matched[0] !== 1))
        return { id: ref.id, score: 0 };
      const authorPresent = author.length >= 2 && author.every((w) => seen.has(w));
      const seriesPresent = series.length > 0 && series.every((w) => seen.has(w));
      // Extra title evidence distinguishes a specific book from a shorter nested title.
      return {
        id: ref.id,
        score:
          matched.reduce<number>((s, v) => s + v, 0) / required.length +
          0.08 * Math.min(5, required.length) +
          (authorPresent ? 0.14 : 0) +
          (seriesPresent ? 0.05 : 0),
      };
    })
    .sort((a, b) => b.score - a.score);
  const [best, next] = ranked;
  return best && best.score > 0 && best.score - (next?.score ?? 0) >= 0.07 ? best.id : null;
}

function legibleTitle(text: string, confidence: number) {
  return !credit.test(text) && /\p{L}{2}/u.test(text) && confidence >= (text.length < 3 ? 85 : 45);
}
export function coverWords(
  text: string,
  refs: readonly Identity[] = [],
  layout: readonly PrintedLine[] = [],
) {
  const lines = layout.length
    ? layout
    : text
        .split(/\r?\n/)
        .map((line, i) => ({ text: line, top: i * 2, height: 1, confidence: 100 }));
  const knownAuthors = new Map(
    refs.filter((r) => r.author).map((r) => [normalized(r.author ?? ""), r.author ?? ""]),
  );
  const knownSeries = new Set(refs.filter((r) => r.series).map((r) => normalized(r.series ?? "")));
  let author = "";
  const candidates = [];
  for (const line of lines) {
    const printed = line.text.trim();
    const name =
      byline.exec(printed)?.[1] ??
      knownAuthors.get(normalized(printed)) ??
      (initialName.test(printed) ? printed : "");

    if (name) {
      author ||= name;
      continue;
    }
    if (!legibleTitle(printed, line.confidence)) continue;
    candidates.push({
      ...line,
      text: printed,
      series: knownSeries.has(normalized(printed)),
      volume: volume.test(printed),
    });
  }
  return { title: bookTitle(candidates, layout.length > 0), author: author.slice(0, 180) };
}

function bookTitle(
  candidates: (PrintedLine & { series: boolean; volume: boolean })[],
  hasLayout: boolean,
) {
  let books = candidates.filter((l) => !l.series && !l.volume);
  if (!books.length) books = candidates;
  const best = [...books].sort(
    (a, b) => b.height * (0.6 + b.confidence / 250) - a.height * (0.6 + a.confidence / 250),
  )[0];
  if (!best) return "";
  // Join neighbouring lines of similar size when the title wraps across the art.
  const ordered = [...books].sort((a, b) => a.top - b.top);
  const at = ordered.indexOf(best);
  const joins = (first: PrintedLine, second: PrintedLine) =>
    hasLayout &&
    Math.min(first.height, second.height) >= 0.76 * Math.max(first.height, second.height) &&
    second.top - first.top - first.height <= 0.85 * Math.max(first.height, second.height);
  let start = at,
    end = at;
  while (start > 0 && joins(ordered[start - 1] ?? best, ordered[start] ?? best)) start--;
  while (end + 1 < ordered.length && joins(ordered[end] ?? best, ordered[end + 1] ?? best)) end++;
  const cluster = ordered.slice(start, end + 1);
  const tied = ordered.filter(
    (line) =>
      !cluster.includes(line) &&
      line.height >= 0.93 * best.height &&
      line.confidence >= best.confidence - 8,
  );
  // When typography gives no distinction, keep all equally prominent words in the editable query.
  return ordered
    .filter((line) => cluster.includes(line) || tied.includes(line))
    .map((line) => line.text)
    .join(" ")
    .slice(0, 180);
}
