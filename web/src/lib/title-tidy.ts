// Tidying titles that came from file names: text arithmetic only. Nothing
// here changes a title by itself: the parent sees each new title beside the one it replaces.

/** Windows-1252 characters that are not at their own code point, by the byte they stand for. */
const CP1252: Record<string, number> = {
  "€": 0x80,
  "‚": 0x82,
  ƒ: 0x83,
  "„": 0x84,
  "…": 0x85,
  "†": 0x86,
  "‡": 0x87,
  ˆ: 0x88,
  "‰": 0x89,
  Š: 0x8a,
  "‹": 0x8b,
  Œ: 0x8c,
  Ž: 0x8e,
  "‘": 0x91,
  "’": 0x92,
  "“": 0x93,
  "”": 0x94,
  "•": 0x95,
  "–": 0x96,
  "—": 0x97,
  "˜": 0x98,
  "™": 0x99,
  š: 0x9a,
  "›": 0x9b,
  œ: 0x9c,
  ž: 0x9e,
  Ÿ: 0x9f,
};

/** Text whose UTF-8 bytes were once read as Windows-1252 ("CafÃ©") put right. Other text
 *  comes back as it is: bytes that are not valid UTF-8 mean it was never scrambled. */
export function unscramble(text: string): string {
  if (!/[\u00c2-\u00f4]/.test(text)) return text; // no byte that starts a longer character
  const bytes: number[] = [];
  for (const ch of text) {
    const code = ch.codePointAt(0) ?? 0,
      byte = code < 0x100 ? code : CP1252[ch];
    if (byte === undefined) return text;
    bytes.push(byte);
  }
  try {
    const fixed = new TextDecoder("utf-8", { fatal: true }).decode(new Uint8Array(bytes));
    return /\p{Cc}/u.test(fixed) ? text : fixed;
  } catch {
    return text;
  }
}

// clean is what one title can be told by itself: scrambled letters, and the marks file names
// use where a space was meant.
function clean(text: string): string {
  let out = unscramble(unscramble(text)).replace(/_|%20/g, " ");
  if (!/\s/.test(out) && (out.match(/\./g) ?? []).length >= 2) out = out.replace(/\./g, " ");
  return out.replace(/\s+/g, " ").trim();
}

// A track number at the start: "01 ", "01 - ", "01. ", "(01) ", "1-01 " for disc and track.
// Four digits are a year, and a number that runs into a word ("1st") is part of the title.
const LEAD = /^[([]?(?:(\d{1,2})[-.](\d{1,3})|(\d{1,3}))[)\]]?(?:\s*[-–—.:]+\s*|\s+)(?=\S)/;

// withoutNumbers drops the track numbers only when every title has one, they rise down the
// list, and what is left still tells the titles apart. "101 Dalmatians" among other titles
// keeps its number, and so do "1 Fish" and "2 Fish".
function withoutNumbers(titles: string[]): string[] | null {
  if (titles.length < 2) return null;
  const rest: string[] = [];
  let last = -1;
  for (const title of titles) {
    const found = LEAD.exec(title);
    if (!found) return null;
    const n =
      found[3] !== undefined ? Number(found[3]) : Number(found[1]) * 1000 + Number(found[2]);
    if (n <= last) return null;
    last = n;
    rest.push(title.slice(found[0].length));
  }
  return new Set(rest.map((r) => r.toLowerCase())).size === rest.length ? rest : null;
}

const JOIN = /\s[-–—|]\s|:\s/g; // what stands between a book's name and a chapter's
const TAIL = /\s[-–—|]\s|\s[([]/; // and before a name or a note at the end

// withoutPrefix drops what every title starts with, up to the last join in it: the book's
// name before each chapter's. Three titles at least, so that two alike are not enough.
function withoutPrefix(titles: string[]): string[] | null {
  if (titles.length < 3) return null;
  let shared = titles[0] ?? "";
  for (const title of titles) while (!title.startsWith(shared)) shared = shared.slice(0, -1);
  let cut = 0;
  for (const join of shared.matchAll(JOIN)) cut = join.index + join[0].length;
  if (cut < 3) return null;
  const rest = titles.map((title) => title.slice(cut));
  return rest.some((r) => r.trim() === "") ? null : rest;
}

// withoutSuffix drops what every title ends with, from the first join in it: " - The Hobbit"
// or " (Unabridged)".
function withoutSuffix(titles: string[]): string[] | null {
  if (titles.length < 3) return null;
  let shared = titles[0] ?? "";
  for (const title of titles) while (!title.endsWith(shared)) shared = shared.slice(1);
  const start = TAIL.exec(shared)?.index;
  if (start === undefined) return null;
  const drop = shared.length - start;
  const rest = titles.map((title) => title.slice(0, title.length - drop));
  return rest.some((r) => r.trim() === "") ? null : rest;
}

const NUMBERED = /\b(chapter|part|book|track|disc|cd|episode|section|volume|story)\s*0*(\d+)\b/gi;

// finish writes "Chapter 01" and "Chapter01" as "Chapter 1" and takes stray joins off the ends.
const finish = (text: string): string =>
  text
    .replace(NUMBERED, "$1 $2")
    .replace(/^[\s\-–—|:]+|[\s\-–—|:]+$/g, "")
    .replace(/\s+/g, " ");

/** The titles a list of chapters, or of one chapter's tracks, would have once tidied, in the
 *  same order. A title that needs nothing comes back as it is, and none comes back empty. */
export function tidyTitles(titles: readonly string[]): string[] {
  let list = titles.map(clean);
  for (let pass = 0; pass < 3; pass++) {
    const before = list.join("\n");
    list = withoutPrefix(list) ?? list;
    list = withoutNumbers(list) ?? list;
    list = withoutSuffix(list) ?? list;
    if (list.join("\n") === before) break;
  }
  return list.map(
    (title, i) => finish(title) || finish(clean(titles[i] ?? "")) || (titles[i] ?? ""),
  );
}
