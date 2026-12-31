import type { ListeningKind } from "../listening";
import { m } from "../paraglide/messages.js";
import type { Figure, ReviewCard } from "./scene";

interface Label {
  name: string;
  help: string;
}
const label = (name: string, help: string): Label => ({ name, help });

/** A picture's name and what it shows, for the list parents choose from. */
export function cardLabel(card: ReviewCard, kind: ListeningKind): Label {
  const labels: Record<ReviewCard, () => Label> = {
    summary: () =>
      label(
        {
          week: m.review_card_summary_week,
          month: m.review_card_summary_month,
          year: m.review_card_summary_year,
        }[kind](),
        m.review_card_summary_help(),
      ),
    countdown: () => label(m.review_card_countdown(), m.review_card_countdown_help()),
    top_card: () => label(m.review_top_card(), m.review_card_top_card_help()),
    top_five: () => label(m.review_card_top_five(), m.review_card_top_five_help()),
    top_day: () => label(m.review_top_day(), m.review_card_top_day_help()),
    days: () => label(m.review_day_by_day(), m.review_card_days_help()),
    records: () =>
      label(
        kind === "year" ? m.review_card_records_year() : m.review_card_records_month(),
        m.review_card_records_help(),
      ),
    calendar: () => label(m.review_card_calendar(), m.review_card_calendar_help()),
    finished: () => label(m.review_card_finished(), m.review_card_finished_help()),
    how_far: () => label(m.review_how_far(), m.review_card_how_far_help()),
    when: () => label(m.review_when(), m.review_card_when_help()),
    repeat: () => label(m.review_on_repeat(), m.review_card_repeat_help()),
    versus: () =>
      label(
        { week: m.review_versus_week, month: m.review_versus_month, year: m.review_versus_year }[
          kind
        ](),
        m.review_card_versus_help(),
      ),
    first_plays: () => label(m.review_first_plays(), m.review_card_first_plays_help()),
    players: () => label(m.review_by_player(), m.review_card_players_help()),
  };
  return labels[card]();
}

export const figureLabels: Record<Figure, () => string> = {
  time: m.stats_total,
  finished: m.stats_finished,
  sessions: m.stats_sessions,
  cards: m.stats_cards,
  top_card: m.review_top_card,
  top_when: m.review_figure_top_when,
};
