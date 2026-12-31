// The builder's codes in the parent's language: draft problems, upload failures and errors.
import type { BuilderLimits, Problem } from "./api/types.gen";
import { m } from "./paraglide/messages.js";
import { reasonLabel } from "./service-labels";

// Problems with the card as a whole that need no figures.
const CARD_PROBLEMS: Record<string, () => string> = {
  no_items: m.builder_problem_no_items,
  description_too_long: m.builder_problem_description_too_long,
  cover_unknown: m.builder_problem_cover_unknown,
};

// Problems with one chapter, given its number n.
const ITEM_PROBLEMS: Record<string, (n: number, limits: BuilderLimits) => string> = {
  item_title_missing: (n) => m.builder_problem_item_title_missing({ n }),
  item_title_too_long: (n, limits) =>
    m.builder_problem_item_title_too_long({ n, max: limits.title_max }),
  item_source_missing: (n) => m.builder_problem_item_source_missing({ n }),
  audio_pending: (n) => m.builder_problem_audio_pending({ n }),
  track_too_long: (n, limits) =>
    m.builder_problem_track_too_long({ n, minutes: Math.round(limits.track_seconds / 60) }),
  stream_url_invalid: (n) => m.builder_problem_stream_url_invalid({ n }),
  web_icon_invalid: (n) => m.builder_problem_web_icon_invalid({ n }),
  label_too_long: (n, limits) => m.builder_problem_label_too_long({ n, max: limits.label_max }),
  label_invalid: (n) => m.builder_problem_label_invalid({ n }),
  source_and_tracks: (n) => m.builder_problem_source_and_tracks({ n }),
  chapter_too_many_tracks: (n, limits) =>
    m.builder_problem_chapter_too_many_tracks({ n, max: limits.tracks }),
};

export function problemLabel(p: Problem, limits: BuilderLimits): string {
  const n = p.item,
    plain = CARD_PROBLEMS[p.code];
  if (plain) return plain();
  if (p.track) return trackProblemLabel(n, p.track, p.code);
  switch (p.code) {
    case "title_missing":
      return m.builder_problem_title_missing();
    case "title_too_long":
      return m.builder_problem_title_too_long({ max: limits.title_max });
    case "card_full":
      return m.builder_problem_card_full({
        tracks: limits.tracks,
        hours: Math.round(limits.card_seconds / 3600),
        mb: Math.round(limits.card_bytes / (1 << 20)),
      });
    default:
      return ITEM_PROBLEMS[p.code]?.(n, limits) ?? m.builder_problem_item_unusable({ n });
  }
}

// trackProblemLabel names a problem with one track of a chapter with several.
function trackProblemLabel(n: number, track: number, code: string): string {
  switch (code) {
    case "item_title_missing":
      return m.builder_problem_track_title_missing({ n, track });
    case "item_source_missing":
      return m.builder_problem_track_source_missing({ n, track });
    case "audio_pending":
      return m.builder_problem_track_pending({ n, track });
    default:
      return m.builder_problem_track_unusable({ n, track });
  }
}

export function failureLabel(code: string): string {
  switch (code) {
    case "transcode_timeout":
      return m.builder_failure_timeout();
    case "audio_format_missing":
      return m.builder_failure_format();
    case "sign_in_required":
    case "studio_sign_in_required":
      return m.builder_error_sign_in();
    case "upload_cancelled":
      return m.builder_failure_cancelled();
    case "uploads_busy":
      return m.builder_error_busy();
    case "transcode_failed":
      return m.builder_failure_transcode();
    default:
      return copyFailureLabel(code);
  }
}

// A copied piece's failures: the server's own, or a connected service's reason.
const COPY_FAILURES: Record<string, () => string> = {
  copy_no_space: m.copy_failure_no_space,
  copy_too_large: m.copy_failure_too_large,
  copy_short: m.copy_failure_short,
  copy_changed: m.copy_failure_changed,
  copy_cancelled: m.copy_failure_cancelled,
  copy_interrupted: m.copy_failure_interrupted,
  copy_unknown: m.copy_failure_interrupted,
  copy_spool: m.copy_failure_spool,
  copy_unavailable: m.copy_failure_unavailable,
  copy_spool_full: m.copy_failure_spool_full,
  copy_needs_ffmpeg: m.copy_failure_needs_ffmpeg,
  copy_convert: m.copy_failure_convert,
  copy_kept_gone: m.fit_failure_gone, // a piece of a kept file
  copy_not_audio: m.fit_failure_not_audio,
  fit_unavailable: m.fit_failure_unavailable,
};

function copyFailureLabel(code: string): string {
  const own = COPY_FAILURES[code];
  if (own) return own();
  return code.startsWith("service_")
    ? reasonLabel(code.slice("service_".length))
    : m.builder_failure_upload();
}

const errorMessages: Record<string, () => string> = {
  card_save_uncertain: m.card_history_uncertain,
  cover_invalid: m.builder_error_cover_invalid,
  card_revision_not_found: m.card_history_missing,
  studio_sign_in_required: m.builder_error_sign_in,
  studio_scope_missing: m.builder_error_scope,
  draft_changed: m.builder_error_changed,
  draft_storage_full: m.builder_error_draft_full,
  draft_not_found: m.builder_error_not_found,
  uploads_busy: m.builder_error_busy,
  invalid_draft: m.builder_error_invalid,
  card_changed: m.builder_error_card_changed,
  cover_too_large: m.builder_error_cover_invalid,
  cover_not_found: m.cover_editor_open_failed,
  card_not_editable: m.builder_error_not_editable,
  card_not_found: m.builder_error_card_not_found,
  nothing_to_undo: m.builder_error_nothing_to_undo,
  icon_upload_failed: m.pixel_upload_failed,
  icon_invalid: m.pixel_invalid,
};

export function errorLabel(code: string): string {
  const message = Object.hasOwn(errorMessages, code) ? errorMessages[code] : undefined;
  return (message ?? m.builder_error_unavailable)();
}

// Why a file could not be kept or laid out to be cut, by the server's code.
const FIT_FAILURES: Record<string, () => string> = {
  kept_not_audio: m.fit_failure_not_audio,
  copy_not_audio: m.fit_failure_not_audio,
  kept_not_found: m.fit_failure_gone,
  copy_kept_gone: m.fit_failure_gone,
  fit_busy: m.fit_failure_busy,
  fit_unavailable: m.fit_failure_unavailable,
  media_full: m.fit_failure_full,
  media_off: m.fit_failure_off,
  media_unavailable: m.fit_failure_off,
  media_invalid: m.fit_failure_kind,
  upload_cancelled: m.fit_failure_stopped,
  uploads_busy: m.fit_failure_busy,
};

/** A failure to make a file fit, in the parent's language. count is how many chapters there
 *  was no room for. */
export function fitFailure(code: string, count = 0): string {
  if (code === "fit_no_room") return m.fit_failure_no_room({ count });
  return FIT_FAILURES[code]?.() ?? m.fit_failure_other();
}

const FETCH_FAILURES: Record<string, () => string> = {
  fetch_invalid: m.fetch_failure_invalid,
  fetch_blocked: m.fetch_failure_blocked,
  fetch_refused: m.fetch_failure_refused,
  fetch_not_audio: m.fetch_failure_not_audio,
  fetch_stream: m.fetch_failure_stream,
  fetch_too_big: m.fetch_failure_too_big,
  fetch_stalled: m.fetch_failure_stalled,
  fetch_failed: m.fetch_failure_failed,
  fetch_cancelled: m.fetch_failure_stopped,
  fetch_keep: m.fetch_failure_keep,
  fetch_busy: m.fetch_failure_busy,
  fetch_unavailable: m.fetch_failure_unavailable,
  fetch_unknown: m.fetch_failure_unknown,
  media_off: m.fetch_failure_unavailable,
  media_full: m.fit_failure_full,
};

/** Why this server did not fetch a file from a web address, in the parent's language. */
export function fetchFailure(code: string): string {
  return FETCH_FAILURES[code]?.() ?? m.fetch_failure_other();
}
