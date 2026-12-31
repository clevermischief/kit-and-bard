// The label a chapter carries on the player, told from its title. A card
// numbers its chapters by their place, so a book that opens with credits and a prologue shows
// "3" for Chapter 1. Here the number follows the book: text arithmetic only, and the parent
// sees every label before it is set.

const ONES = [
  "zero",
  "one",
  "two",
  "three",
  "four",
  "five",
  "six",
  "seven",
  "eight",
  "nine",
  "ten",
  "eleven",
  "twelve",
  "thirteen",
  "fourteen",
  "fifteen",
  "sixteen",
  "seventeen",
  "eighteen",
  "nineteen",
];
const TENS = ["twenty", "thirty", "forty", "fifty", "sixty", "seventy", "eighty", "ninety"];
const ROMAN = /^(?=[ivxl])(xl|l?x{0,3})(ix|iv|v?i{0,3})$/; // up to 89: no chapter needs more
const ROMAN_VALUE: Record<string, number> = { i: 1, v: 5, x: 10, l: 50 };

function wordNumber(text: string): number | null {
  const [first = "", second = ""] = text.toLowerCase().split(/[-\s]+/);
  const ones = ONES.indexOf(first),
    tens = TENS.indexOf(first);
  if (ones >= 0 && second === "") return ones;
  if (tens < 0) return null;
  if (second === "") return (tens + 2) * 10;
  const unit = ONES.indexOf(second);
  return unit >= 1 && unit <= 9 ? (tens + 2) * 10 + unit : null;
}

function romanNumber(text: string): number | null {
  const lower = text.toLowerCase();
  if (!ROMAN.test(lower)) return null;
  let total = 0;
  for (let i = 0; i < lower.length; i++) {
    const here = ROMAN_VALUE[lower[i] ?? ""] ?? 0,
      next = ROMAN_VALUE[lower[i + 1] ?? ""] ?? 0;
    total += here < next ? -here : here;
  }
  return total;
}

/** A number written as digits, as words up to ninety-nine, or in Roman numerals. */
export function numberFrom(token: string): number | null {
  const text = token.trim();
  if (/^\d{1,3}$/.test(text)) return Number(text);
  const two = wordNumber(text);
  if (two !== null) return two;
  const first = text.split(/[-\s]+/)[0] ?? "";
  return wordNumber(first) ?? romanNumber(first);
}

const TOKEN = String.raw`(\d{1,3}\b|[a-z]+(?:[-\s][a-z]+)?)`;
// The nearest name wins: "Book 2 - Chapter 1" is chapter 1, and a part is asked before a book.
const NAMES = [
  "chapter|chap|ch",
  "episode|ep|story|track|section|lesson",
  "part|pt",
  "book|volume|vol",
].map((names) => new RegExp(String.raw`\b(?:${names})(?![a-z])\.?\s*${TOKEN}`, "gi"));

function namedNumber(title: string): number | null {
  for (const name of NAMES)
    for (const found of title.matchAll(name)) {
      const n = numberFrom(found[1] ?? "");
      if (n !== null) return n;
    }
  return null;
}

const LEAD = /^[([]?\d{1,3}(?:[-.]\d{1,3})?[)\]]?(?:\s*[-–—.:]+\s*|\s+|$)/;

// What a chapter that is not part of the story is called, and the letter it carries. The
// household's own cards from Yoto label such chapters with single letters.
const SPECIAL: [RegExp, string][] = [
  [/^prologue\b/i, "P"],
  [/^epilogue\b/i, "E"],
  [/^(?:introduction|intro|foreword|preface|dedication)\b/i, "I"],
  [/^(?:(?:opening|closing|end)\s+)?credits\b|^outro\b/i, "C"],
  [/^(?:afterword|author['’]?s\s+note|acknowledge?ments|about\s+the\s+author)\b/i, "A"],
];

// special is the letter of a title that starts with one of those names, after any track
// number, or whose last part is nothing but one: "01 - The Wood - Prologue". A chapter that
// only mentions one ("Chapter 3: Epilogue of a Dream") is a chapter.
function special(title: string): string | null {
  const text = title.trim().replace(LEAD, ""),
    last = (text.split(/\s[-–—|]\s|:\s/).pop() ?? "").trim();
  for (const [name, letter] of SPECIAL) {
    if (name.test(text)) return letter;
    if (name.test(last) && last.replace(name, "").trim() === "") return letter;
  }
  return null;
}

// A track number at the start, "12. " or "1-12 " for disc and track.
function leadingNumber(title: string): number | null {
  const found = /^[([]?(?:\d{1,2}[-.])?(\d{1,3})[)\]]?(?:\s*[-–—.:]+\s*|\s+|$)/.exec(title.trim());
  return found ? Number(found[1]) : null;
}

/** The label each chapter would carry, in order. A chapter that names its own number keeps
 *  it, one that names none counts on from the chapter before, and a prologue, an epilogue,
 *  an introduction, credits or an afterword carries a letter and is not counted. A number at
 *  the start of a title counts only when every chapter of the story has one: "3 Little Pigs"
 *  among other stories is a name, not a place. */
export function chapterLabels(titles: readonly string[]): string[] {
  const letters = titles.map(special),
    named = titles.map(namedNumber),
    leading = titles.map(leadingNumber);
  const story = titles.map((_, i) => i).filter((i) => letters[i] === null),
    numbered = story.length >= 2 && story.every((i) => named[i] !== null || leading[i] !== null);
  let last = 0;
  return titles.map((_, i) => {
    const letter = letters[i] ?? null;
    if (letter !== null) return letter;
    last = named[i] ?? (numbered ? leading[i] : null) ?? last + 1;
    return String(last);
  });
}

/** One chapter whose label would change: what it shows now and what it would show. */
export interface LabelChange {
  index: number;
  now: string;
  next: string;
}

/** The chapters whose label would change, given each chapter's title, its own label ("" when
 *  the card numbers it) and its place on its card, which is what an empty label shows. A
 *  label the parent typed that is not a number is theirs and stays. */
export function labelChanges(
  chapters: readonly { title: string; label: string; place: number }[],
): LabelChange[] {
  const next = chapterLabels(chapters.map((c) => c.title));
  const changes: LabelChange[] = [];
  chapters.forEach((chapter, index) => {
    const own = chapter.label.trim(),
      now = own || String(chapter.place),
      wanted = next[index] ?? now;
    if (own !== "" && !/^\d+$/.test(own)) return;
    if (wanted !== now) changes.push({ index, now, next: wanted });
  });
  return changes;
}

/** A chapter's place on its own card, from 1: a long draft is made as several cards, and
 *  each numbers its chapters from the start. Chapters the plan does not know yet follow on
 *  from its last card. */
export function placeOnCard(index: number, plan: readonly { items: number }[]): number {
  let start = 0;
  for (const [n, part] of plan.entries()) {
    if (index < start + part.items || n === plan.length - 1) break;
    start += part.items;
  }
  return index - start + 1;
}

/** The number whose picture a chapter with no icon of its own shows: its label's when the
 *  label is a number, its place when it has no label, and none for any other label, so the
 *  player draws the label itself. The server decides the same way (internal/studio). */
export function numeralFor(label: string, place: number): number | null {
  const own = label.trim();
  if (own === "") return place;
  return /^\d{1,2}$/.test(own) && Number(own) >= 1 ? Number(own) : null;
}
