// Translated text for routine codes. Unknown codes fall back to a generic label, never the raw code.
import type { Note, Step } from "./api/types.gen";
import { m } from "./paraglide/messages.js";

const steps: Record<string, () => string> = {
  volume: m.routine_step_volume,
  ramp: m.routine_step_ramp,
  light: m.routine_step_light,
  play: m.routine_step_play,
  next: m.routine_step_next,
  wait: m.routine_step_wait,
  sleep: m.routine_step_sleep,
  pauses: m.routine_step_pauses,
  routine: m.routine_step_routine,
  stop: m.routine_step_stop,
};

const statuses: Record<string, () => string> = {
  upcoming: m.routine_status_upcoming,
  due: m.routine_status_due,
  missed: m.routine_status_missed,
  waiting: m.routine_status_waiting,
  running: m.routine_status_running,
  done: m.routine_status_done,
  yielded: m.routine_status_yielded,
  cancelled: m.routine_status_cancelled,
  superseded: m.routine_status_superseded,
  skipped: m.routine_status_skipped,
  interrupted: m.routine_status_interrupted,
  failed: m.routine_status_failed,
};

const details: Record<string, () => string> = {
  card_inserted: m.routine_detail_card_inserted,
  alarm: m.routine_detail_alarm,
  paused_on_player: m.routine_detail_paused_on_player,
  player_off: m.routine_detail_player_off,
  something_else: m.routine_detail_something_else,
  skipped_on_player: m.routine_detail_skipped_on_player,
  card_switched: m.routine_detail_card_switched,
  parent_stopped: m.routine_detail_parent_stopped,
  cancelled: m.routine_detail_cancelled,
  replaced: m.routine_detail_replaced,
  chained: m.routine_detail_chained,
  restarted: m.routine_detail_restarted,
  command_rejected: m.routine_detail_command_failed,
  command_failed: m.routine_detail_command_failed,
  card_did_not_start: m.routine_detail_card_did_not_start,
  did_not_pause: m.routine_detail_did_not_pause,
  chain_limit: m.routine_detail_chain_limit,
  no_listening: m.routine_detail_no_listening,
  nothing_played: m.routine_detail_nothing_played,
  play_not_pressed: m.routine_detail_play_not_pressed,
  same_minute: m.routine_detail_same_minute,
  manual_run: m.routine_detail_manual_run,
  newer_start: m.routine_detail_newer_start,
  already_running: m.routine_detail_already_running,
  parent_skipped: m.routine_detail_parent_skipped,
  not_in_use: m.routine_detail_not_in_use,
};

export const stepLabel = (type: string): string => (steps[type] ?? m.routine_step_unknown)();
export const statusLabel = (status: string): string =>
  (statuses[status] ?? m.routine_status_unknown)();
export const detailLabel = (detail: string): string =>
  detail ? (details[detail] ?? m.routine_detail_other)() : "";

export function noteLabel(note: Note): string {
  switch (note.code) {
    case "volume_kept":
      return m.routine_note_volume_kept();
    case "volume_limited":
      return m.routine_note_volume_limited({ level: note.value ?? "" });
    case "light_skipped":
      return m.routine_note_light_skipped();
    case "sleep_kept":
      return m.routine_note_sleep_kept();
    case "card_finished":
      return m.routine_note_card_finished();
    case "all_pauses_used":
      return m.routine_note_all_pauses_used();
    case "pause_refused":
      return m.routine_note_pause_refused();
    case "listening":
      return m.routine_note_listening();
    case "paused":
      return m.routine_note_paused({ count: note.value ?? "" });
    case "play_pressed":
      return m.routine_note_play_pressed();
    case "skipped":
      return m.routine_note_skipped({ step: stepLabel(note.value ?? "") });
    default:
      return m.routine_note_other();
  }
}

type Names = { card: (id: string) => string; routine: (id: number) => string };

const summaries: Record<string, (step: Step, names: Names, minutes: number) => string> = {
  volume: (step) => m.routine_summary_volume({ level: step.level ?? 0 }),
  ramp: (step, _, minutes) =>
    step.from === undefined || step.from === null
      ? m.routine_summary_ramp({ level: step.level ?? 0, minutes })
      : m.routine_summary_ramp_from({ from: step.from, level: step.level ?? 0, minutes }),
  play: (step, names) => m.routine_summary_play({ card: names.card(step.card_id ?? "") }),
  next: (step, names) => m.routine_summary_next({ card: names.card(step.card_id ?? "") }),
  wait: (step, _, minutes) => `${stepLabel(step.type)} · ${m.routine_minutes({ minutes })}`,
  sleep: (step, _, minutes) => `${stepLabel(step.type)} · ${m.routine_minutes({ minutes })}`,
  pauses: (step) => m.routine_summary_pauses({ pauses: step.pauses ?? 0 }),
  routine: (step, names) =>
    m.routine_summary_routine({ name: names.routine(step.routine_id ?? 0) }),
};

// A short line for a step in the list, e.g. "Volume 6" or "Wait · 5 min".
export function stepSummary(
  step: Step,
  cardTitle: (id: string) => string,
  routineName: (id: number) => string,
): string {
  const summary = summaries[step.type];
  return summary
    ? summary(step, { card: cardTitle, routine: routineName }, Math.round((step.seconds ?? 0) / 60))
    : stepLabel(step.type);
}

// Monday-first short weekday names in the browser's language.
export function weekdayNames(locale?: string): string[] {
  const format = new Intl.DateTimeFormat(locale, { weekday: "short" });
  return Array.from({ length: 7 }, (_, i) => format.format(new Date(2024, 0, 1 + i))); // 2024-01-01 was a Monday
}

export function daysSummary(days: string, names: string[]): string {
  if (days === "1111111") return m.routine_every_day();
  if (days === "1111100") return m.routine_weekdays();
  if (days === "0000011") return m.routine_weekends();
  return names.filter((_, i) => days[i] === "1").join(", ") || m.routine_no_days();
}

// A note with its time first, so a run reads as a timeline.
export function timedNote(note: Note, time: Intl.DateTimeFormat): string {
  return note.at ? `${time.format(note.at)} · ${noteLabel(note)}` : noteLabel(note);
}
