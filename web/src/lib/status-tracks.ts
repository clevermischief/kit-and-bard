import type { PlayerList, Report, Result, SystemStatus, Verdict } from "./api/types.gen";
import type { Internet, Mark, PhoneTrack } from "./connection";
import { m } from "./paraglide/messages.js";
import { momentText } from "./time-format";

// The Status page's two tracks in plain words. The server lines read the same
// verdict as the banner first, so the page and the banner never disagree; the latest
// diagnostics round, the players and the sign-ins fill in the rest. A confirmed cause's line
// takes the banner's tone: home internet and sign-in are errors, Yoto and the live link warnings.

/** info is a plain fact with no judgement, such as when a player last spoke. */
export type LineState = Mark | "info";

export interface Line {
  key: string;
  label: string;
  state: LineState;
  value: string;
}

/** The latest outside check from this phone, whichever path ran it. */
export interface OutsideCheck {
  result: Internet;
  at: number;
}

export interface ServerEvidence {
  verdict: Verdict | null;
  report: Report | null;
  players: PlayerList | null;
  status: SystemStatus | null;
}

const line = (key: string, label: string, state: LineState, value: string): Line => ({
  key,
  label,
  state,
  value,
});

function networkLine(phone: PhoneTrack): Line {
  const label = m.track_network();
  if (!phone.online) return line("network", label, "error", m.track_offline());
  switch (phone.link) {
    case "wifi":
      return line("network", label, "ok", m.track_wifi());
    case "cellular":
      return line("network", label, "ok", m.track_cellular());
    case "ethernet":
      return line("network", label, "ok", m.track_wired());
    default:
      return line("network", label, "ok", m.track_link_unknown());
  }
}

function reachLine(phone: PhoneTrack): Line {
  const label = m.track_reaches_kb();
  if (phone.restarting) return line("reach", label, "busy", m.track_restarting());
  if (phone.reach === "lost") return line("reach", label, "busy", m.track_checking());
  if (phone.reach === "failing") return line("reach", label, "error", m.track_no());
  return line("reach", label, "ok", m.track_yes());
}

function outsideLine(phone: PhoneTrack, outside: OutsideCheck, now: number): Line {
  const label = m.track_reaches_internet();
  if (!phone.online) return line("outside", label, "error", m.track_no_network());
  switch (outside.result) {
    case "checking":
      return line("outside", label, "busy", m.track_checking());
    case "ok":
      return line(
        "outside",
        label,
        "ok",
        m.track_checked_ok({ time: momentText(outside.at, now) }),
      );
    // Reaching Kit & Bard proves this phone's network works locally, so a failed outside check
    // there is a warning; it is unproven in every browser yet.
    case "failed":
      return line(
        "outside",
        label,
        phone.reach === "ok" ? "warn" : "error",
        m.track_checked_failed({ time: momentText(outside.at, now) }),
      );
    default:
      return line("outside", label, "unknown", m.track_not_checked());
  }
}

/** This phone: its network, whether it reaches Kit & Bard, and whether it reaches anything online. */
export function phoneLines(phone: PhoneTrack, outside: OutsideCheck, now: number): Line[] {
  return [networkLine(phone), reachLine(phone), outsideLine(phone, outside, now)];
}

const FAILED = new Set([
  "dns_failed",
  "tcp_failed",
  "tls_failed",
  "http_failed",
  "resolver_failed",
]);
const YOTO = new Set(["broker", "api", "authentication"]);

/** Reachable and failed rows only; a blocked or deferred row reached no conclusion. */
function tally(results: Result[]): { ok: number; failed: number } {
  let ok = 0,
    failed = 0;
  for (const r of results) {
    if (r.status === "reachable") ok++;
    else if (FAILED.has(r.status)) failed++;
  }
  return { ok, failed };
}

function untested(report: Report | null): string {
  return report && !report.config.enabled ? m.track_checks_off() : m.track_not_checked();
}

function internetLine(e: ServerEvidence, now: number): Line {
  const label = m.track_reaches_internet();
  const v = e.verdict;
  if (v?.cause === "internet_down")
    return line("internet", label, "error", m.track_down_since({ time: momentText(v.since, now) }));
  // Any answer from outside, Yoto's included, proves the internet works.
  const { ok, failed } = tally(e.report?.results ?? []);
  if (ok > 0) return line("internet", label, "ok", m.track_working());
  if (failed > 0) return line("internet", label, "warn", m.track_last_failed());
  return line("internet", label, "unknown", untested(e.report));
}

function yotoLine(e: ServerEvidence, now: number): Line {
  const label = m.track_reaches_yoto();
  const v = e.verdict;
  if (v?.cause === "internet_down")
    return line("yoto", label, "unknown", m.track_unknown_internet());
  if (v?.cause === "yoto_unreachable") {
    const time = momentText(v.since, now);
    return line(
      "yoto",
      label,
      "warn",
      v.detail === "dns" ? m.track_yoto_dns_since({ time }) : m.track_yoto_down_since({ time }),
    );
  }
  const { ok, failed } = tally((e.report?.results ?? []).filter((r) => YOTO.has(r.kind)));
  if (failed > 0)
    return line("yoto", label, "warn", ok > 0 ? m.track_some_failed() : m.track_last_failed());
  if (ok > 0) return line("yoto", label, "ok", m.track_working());
  return line("yoto", label, "unknown", untested(e.report));
}

function grantLine(key: string, label: string, state: string, signIn: boolean): Line {
  if (signIn || state === "needs_sign_in")
    return line(key, label, "error", m.status_account_sign_in());
  switch (state) {
    case "ok":
      return line(key, label, "ok", m.track_yes());
    case "refreshing":
      return line(key, label, "busy", m.status_account_refreshing());
    case "not_linked":
      return line(key, label, "unknown", m.status_account_unlinked());
    default:
      return line(key, label, "unknown", m.track_cant_tell());
  }
}

function signInLines(e: ServerEvidence): Line[] {
  const grant = e.verdict?.cause === "sign_in" ? e.verdict.grant : "";
  const lines = [
    grantLine(
      "players-grant",
      m.track_sign_in_players(),
      e.status?.account ?? "",
      grant === "players",
    ),
  ];
  const studio = e.status?.studio_account ?? "not_required";
  if (studio !== "not_required")
    lines.push(grantLine("studio-grant", m.track_sign_in_studio(), studio, grant === "studio"));
  return lines;
}

function liveLine(e: ServerEvidence, now: number): Line {
  const label = m.track_live();
  const v = e.verdict;
  if (v?.cause === "internet_down")
    return line("live", label, "unknown", m.track_unknown_internet());
  if (v?.cause === "yoto_unreachable")
    return line("live", label, "unknown", m.track_unknown_yoto());
  if (v?.cause === "live_link_down")
    return line("live", label, "warn", m.track_live_down_since({ time: momentText(v.since, now) }));
  if (e.players?.status !== "ready")
    return line("live", label, "unknown", m.track_players_unavailable());
  const total = e.players.players.length;
  if (total === 0) return line("live", label, "unknown", m.track_no_players());
  const connected = e.players.players.filter((p) => p.mqtt_session === "connected").length;
  if (connected === total) return line("live", label, "ok", m.track_live_all());
  if (connected === 0) return line("live", label, "warn", m.track_live_none());
  return line("live", label, "warn", m.track_live_some({ connected, total }));
}

function heardLine(e: ServerEvidence, now: number): Line | null {
  if (e.players?.status !== "ready" || e.players.players.length === 0) return null;
  const last = Math.max(0, ...e.players.players.map((p) => p.last_message_at ?? 0));
  return line(
    "heard",
    m.track_heard(),
    "info",
    last > 0 ? momentText(last, now) : m.track_heard_none(),
  );
}

/** The server: its internet, Yoto, the sign-ins and the live link, then when a player last spoke. */
export function serverLines(e: ServerEvidence, now: number): Line[] {
  const heard = heardLine(e, now);
  return [
    internetLine(e, now),
    yotoLine(e, now),
    ...signInLines(e),
    liveLine(e, now),
    ...(heard ? [heard] : []),
  ];
}
