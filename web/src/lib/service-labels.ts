// Connected services' codes in the parent's language: why a service did not answer,
// why a connection could not be made, and the kinds of title. Nothing a service says about
// a failure is ever shown; these are Kit & Bard's own words for its own codes.
import { m } from "./paraglide/messages.js";
import { duration } from "./builder";
import type { ServiceItem } from "./api/types.gen";

const REASONS: Record<string, () => string> = {
  unreachable: m.services_reason_unreachable,
  timeout: m.services_reason_timeout,
  address_refused: m.services_reason_address,
  redirected: m.services_reason_redirected,
  key_refused: m.services_reason_key,
  not_granted: m.services_reason_grant,
  no_catalog: m.services_reason_no_catalog,
  unavailable: m.services_reason_unavailable,
  key_unreadable: m.services_reason_sealed,
  listener_unavailable: m.services_reason_listener,
  not_found: m.services_reason_not_found,
  files_unavailable: m.services_reason_files,
  files_preparing: m.services_reason_preparing,
};

// reasonLabel says why a service did not answer as wanted. Codes that only mean "this is
// not such a service" share one sentence.
export function reasonLabel(reason: string): string {
  return (REASONS[reason] ?? m.services_reason_answer)();
}

// connectError says why a connection was not saved: a reason from the service, or what was
// wrong with what the parent typed.
export function connectError(code: string, max: number): string {
  if (code === "invalid_service") return m.services_error_invalid();
  if (code === "too_many_services") return m.services_limit({ max });
  // An address that answers 404 is not a title that went away: it is not such a service.
  if (code === "service_not_found") return m.services_reason_answer();
  return code.startsWith("service_")
    ? reasonLabel(code.slice("service_".length))
    : m.services_error_failed();
}

const KINDS: Record<string, () => string> = {
  audiobook: m.services_kind_audiobook,
  music: m.services_kind_music,
  podcast: m.services_kind_podcast,
  radio: m.services_kind_radio,
  video: m.services_kind_video,
  other: m.services_kind_other,
};

export function kindLabel(kind: string): string {
  return (KINDS[kind] ?? m.services_kind_other)();
}

// lengthLabel is a title's length, said to be about that long unless the service says it is
// exact, or "" when the service gave none.
export function lengthLabel(item: ServiceItem): string {
  if (item.seconds <= 0) return "";
  return item.approximate
    ? m.services_length_about({ length: duration(item.seconds) })
    : duration(item.seconds);
}
