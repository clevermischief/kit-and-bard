// What a review picture is drawn from, and which pictures a period has.
import type { LibraryCard, ListeningCard, ListeningReport } from "../api/types.gen";
import type { ListeningKind } from "../listening";
import type { Look, Picture } from "./pen";

export const REVIEW_CARDS = [
  "summary",
  "countdown",
  "top_card",
  "top_five",
  "top_day",
  "days",
  "records",
  "calendar",
  "finished",
  "how_far",
  "when",
  "repeat",
  "versus",
  "first_plays",
  "players",
] as const;
export type ReviewCard = (typeof REVIEW_CARDS)[number];
export const FIGURES = ["time", "finished", "sessions", "cards", "top_card", "top_when"] as const;
export type Figure = (typeof FIGURES)[number];
export type TileSize = "small" | "medium" | "large";

/** The parent's choices for the pictures on screen. They never change a number. */
export interface Choices {
  /** null: the period's cards, most played first. */
  covers: string[] | null;
  tile: TileSize;
  tilted: boolean;
  titles: boolean;
  label: string;
  note: string;
  hidden: Figure[];
}
export const startingChoices = (label: string): Choices => ({
  covers: null,
  tile: "medium",
  tilted: true,
  titles: true,
  label,
  note: "",
  hidden: [],
});

export interface Scene {
  report: ListeningReport;
  kind: ListeningKind;
  period: string;
  choices: Choices;
  looks: ReadonlyMap<string, Look>;
  unknown: string;
  icon: Picture | null;
}

export type RankedCard = Pick<ListeningCard, "card_id" | "milliseconds" | "days" | "hidden">;
export type CountdownScene = Pick<Scene, "period" | "icon" | "looks" | "unknown"> & {
  locale?: string;
  report: Pick<ListeningReport, "cards" | "days_counted"> & { played: RankedCard[] };
};

export const HEARD = 30000;
/** Cards that count and may be named: not under the gift embargo, and known by ID. */
export function namedCards<T extends RankedCard>(report: { played: T[] }): T[] {
  return report.played.filter(
    (card) => !card.hidden && card.card_id !== "" && card.milliseconds >= HEARD,
  );
}

export function lookOf(scene: Pick<Scene, "looks" | "unknown">, id: string): Look {
  return scene.looks.get(id) ?? { id, title: scene.unknown, image: null, withheld: true };
}

/** A library card's title; a card the Library does not hold is not named. */
export function shownTitle(
  card: Pick<LibraryCard, "title"> | undefined,
  saved: string,
  unknown: string,
): string {
  return card ? card.title || saved : unknown;
}

/** The covers behind the words, in order. */
export function backgroundIDs(scene: Pick<Scene, "report" | "choices" | "looks">): string[] {
  if (!scene.choices.titles) return [];
  const wanted = scene.choices.covers ?? namedCards(scene.report).map((card) => card.card_id);
  return wanted.filter((id) => scene.looks.get(id)?.image).slice(0, 60);
}

const USUAL: Record<ListeningKind, readonly ReviewCard[]> = {
  week: ["summary", "countdown", "top_day", "days", "finished"],
  month: ["summary", "countdown", "records", "calendar", "finished"],
  year: ["summary", "countdown", "records", "calendar", "finished"],
};
/** What a kind of review can show: a week has no calendar, a longer one no row of days. */
export function offeredCards(kind: ListeningKind): ReviewCard[] {
  const out: readonly ReviewCard[] =
    kind === "week" ? ["records", "calendar"] : ["days", "top_day"];
  return REVIEW_CARDS.filter((card) => !out.includes(card));
}
export function chosenCards(kind: ListeningKind, saved: readonly string[]): ReviewCard[] {
  const offered = offeredCards(kind),
    chosen = saved.flatMap((name) => offered.filter((card) => card === name));
  return chosen.length ? chosen : [...USUAL[kind]];
}

const NEEDS_TITLES: readonly ReviewCard[] = [
  "countdown",
  "top_card",
  "top_five",
  "finished",
  "how_far",
  "repeat",
  "first_plays",
];

/** Whether the period has enough for a picture. */
export function hasEnough(
  card: ReviewCard,
  report: ListeningReport,
  choices: Pick<Choices, "titles">,
): boolean {
  if (!choices.titles && NEEDS_TITLES.includes(card)) return false;
  const named = namedCards(report).length;
  const rules: Record<ReviewCard, () => boolean> = {
    summary: () => true,
    countdown: () => named >= 10,
    top_card: () => named >= 3,
    top_five: () => named >= 3,
    top_day: () => report.top_day !== null,
    days: () => report.days_listened > 0,
    records: () => report.top_day !== null,
    calendar: () => report.days_listened > 0,
    finished: () => report.played.some((c) => c.finishes > 0 && !c.hidden),
    how_far: () =>
      report.rows_covered &&
      report.played.some((c) => !c.hidden && (c.finishes > 0 || c.reached > 0)),
    when: () => report.hours.some((ms) => ms > 0),
    repeat: () => report.repeats.length > 0,
    versus: () => report.previous !== null && report.previous.milliseconds > 0,
    first_plays: () =>
      report.first_plays && namedCards(report).some((c) => c.first_play || c.weeks_running > 1),
    players: () => report.players.length > 1,
  };
  return rules[card]();
}

/** The pictures to show. Under ten cards, Top card and Top five stand in for the countdown. */
export function picturesFor(
  chosen: readonly ReviewCard[],
  report: ListeningReport,
  choices: Pick<Choices, "titles">,
): ReviewCard[] {
  if (report.milliseconds === 0) return [];
  const standIn = chosen.flatMap((card): ReviewCard[] =>
    card === "countdown" && !hasEnough(card, report, choices) ? ["top_card", "top_five"] : [card],
  );
  return [...new Set(standIn)].filter((card) => hasEnough(card, report, choices));
}
