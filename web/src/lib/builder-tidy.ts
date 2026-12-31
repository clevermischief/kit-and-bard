// What tidying would change in a draft: the rules of title-tidy and
// chapter-labels applied to its chapters and tracks, for the parent to look over first.
import { labelChanges, numeralFor, placeOnCard } from "./chapter-labels";
import type { BuilderSession, Row } from "./builder-session.svelte";
import { tidyTitles } from "./title-tidy";

/** One title that would change. track is 0 for the chapter's own title. */
export interface TitleChange {
  row: Row;
  chapter: number;
  track: number;
  before: string;
  after: string;
}

const fits = (text: string, max: number): boolean => [...text].length <= max;

/** The chapter titles, then each chapter's track titles, that tidying would change. A
 *  chapter's tracks are tidied as a list of their own. */
export function titleChanges(rows: readonly Row[], max: number): TitleChange[] {
  const changes: TitleChange[] = [];
  const list = (of: readonly Row[], chapter: number) => {
    const after = tidyTitles(of.map((row) => row.item.title));
    of.forEach((row, i) => {
      const next = after[i] ?? row.item.title;
      if (next !== row.item.title && fits(next, max))
        changes.push({
          row,
          chapter: chapter || i + 1,
          track: chapter ? i + 1 : 0,
          before: row.item.title,
          after: next,
        });
    });
  };
  list(rows, 0);
  rows.forEach((row, i) => list(row.tracks, i + 1));
  return changes;
}

/** One chapter whose player label would change. */
export interface RowLabelChange {
  row: Row;
  chapter: number;
  title: string;
  now: string;
  next: string;
}

/** The chapters whose label would follow the book instead of their place on the card. */
export function rowLabelChanges(session: BuilderSession): RowLabelChange[] {
  const plan = session.view?.plan ?? [];
  return labelChanges(
    session.rows.map((row, i) => ({
      title: row.item.title,
      label: row.item.label ?? "",
      place: placeOnCard(i, plan),
    })),
  ).flatMap(({ index, now, next }) => {
    const row = session.rows[index];
    return row ? [{ row, chapter: index + 1, title: row.item.title, now, next }] : [];
  });
}

/** What a chapter with no icon of its own shows: the picture of its number, or failing that
 *  the label the player will draw in its place ("" for neither). number is the one shown. */
export function numeralOf(
  session: BuilderSession,
  index: number,
  label: string | undefined,
): { url: string; drawn: string; number: number } {
  const n = numeralFor(label ?? "", placeOnCard(index, session.view?.plan ?? []));
  const url = n === null ? "" : session.defaultIcon(n);
  return { url, drawn: url ? "" : (label ?? "").trim(), number: n ?? 0 };
}
