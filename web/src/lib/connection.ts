import type { HealthReport } from "./api/types.gen";

// Connection notices on two tracks. The phone track is what this browser can
// check on its own, so it still works when the server cannot be reached. The server
// track is the server's verdict about its own path to the internet, Yoto and the players.

/** Whether this browser reaches Kit & Bard: lost is inside the grace period. */
export type Reach = "ok" | "lost" | "failing";
/** The outside check, run only while Kit & Bard cannot be reached. */
export type Internet = "unknown" | "checking" | "ok" | "failed";
/** What the browser says about its connection; only Chrome on Android says anything. */
export type Link = "wifi" | "cellular" | "ethernet" | "unknown";

export interface PhoneTrack {
  online: boolean;
  reach: Reach;
  internet: Internet;
  restarting: boolean;
  link: Link;
}

export const INITIAL_PHONE: PhoneTrack = {
  online: true,
  reach: "ok",
  internet: "unknown",
  restarting: false,
  link: "unknown",
};

export type NoticeKind =
  | "phone_offline"
  | "restarting"
  | "away"
  | "phone_network"
  | "internet_down"
  | "yoto_unreachable"
  | "sign_in"
  | "live_link_down"
  | "unconfirmed"
  | "checking";
export type Tone = "info" | "warn" | "error";

export interface ConnectionNotice {
  kind: NoticeKind;
  track: "phone" | "server";
  tone: Tone;
  detail: string;
  grant: string;
  since: number;
}

/** A chip half: a tick, a spinner, a warning, an error or an empty ring for "can't tell". */
export type Mark = "ok" | "busy" | "warn" | "error" | "unknown";

export interface Chip {
  phone: Mark;
  server: Mark;
}

function phoneNotice(kind: NoticeKind, tone: Tone): ConnectionNotice {
  return { kind, track: "phone", tone, detail: "", grant: "", since: 0 };
}

/** The phone track's notice, in priority order: no network, a restart, then reaching home. */
export function phoneTrackNotice(phone: PhoneTrack): ConnectionNotice | null {
  if (!phone.online) return phoneNotice("phone_offline", "warn");
  if (phone.restarting) return phoneNotice("restarting", "info");
  if (phone.reach !== "failing") return null;
  if (phone.internet === "ok") return phoneNotice("away", "error");
  if (phone.internet === "failed") return phoneNotice("phone_network", "error");
  return null; // The outside check is still running.
}

const SERVER_TONES: Partial<Record<string, Tone>> = {
  internet_down: "error",
  sign_in: "error",
  yoto_unreachable: "warn",
  live_link_down: "warn",
  unconfirmed: "warn",
};

export function serverTrackNotice(report: HealthReport | null): ConnectionNotice | null {
  if (!report) return null;
  const v = report.verdict;
  if (v.state === "checking")
    return {
      kind: "checking",
      track: "server",
      tone: "info",
      detail: "",
      grant: "",
      since: v.since,
    };
  const tone = SERVER_TONES[v.cause];
  if (v.state !== "problem" || !tone) return null;
  return {
    kind: v.cause as NoticeKind,
    track: "server",
    tone,
    detail: v.detail,
    grant: v.grant,
    since: v.since,
  };
}

/** Past a broken phone link the server's verdict is unknown, so the phone track wins. */
export function noticeFor(phone: PhoneTrack, server: HealthReport | null): ConnectionNotice | null {
  const own = phoneTrackNotice(phone);
  if (own || phone.reach === "failing") return own;
  return serverTrackNotice(server);
}

export function chipFor(phone: PhoneTrack, server: HealthReport | null): Chip {
  const own = phoneTrackNotice(phone);
  if (own?.kind === "restarting") return { phone: "ok", server: "busy" };
  if (own || phone.reach === "failing") return { phone: own ? "error" : "busy", server: "unknown" };
  const notice = serverTrackNotice(server);
  if (!server) return { phone: "ok", server: "unknown" };
  if (!notice) return { phone: "ok", server: "ok" };
  return {
    phone: "ok",
    server: notice.kind === "checking" ? "busy" : notice.tone === "error" ? "error" : "warn",
  };
}

/** Hiding is per problem: the same problem stays hidden, a different one shows again. */
export function noticeKey(notice: ConnectionNotice): string {
  return `${notice.kind}:${notice.grant}:${notice.since}`;
}

/** Transient states clear by themselves and cannot be hidden. */
export function hideable(notice: ConnectionNotice): boolean {
  return notice.kind !== "checking" && notice.kind !== "restarting";
}

export function linkOf(type: string | undefined): Link {
  return type === "wifi" || type === "cellular" || type === "ethernet" ? type : "unknown";
}

/** The outside check's address for a public resolver IP (the server validated it). */
export function outsideURL(ip: string): string {
  return ip.includes(":") ? `https://[${ip}]/` : `https://${ip}/`;
}
