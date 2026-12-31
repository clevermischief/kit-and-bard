import { getContext, setContext } from "svelte";
import type { ConnectionNotice, Link, NoticeKind } from "./connection";
import type { IconName } from "./components/Icon.svelte";
import type { ConnectionMonitor } from "./connection-monitor.svelte";
import { thisDevice } from "./device";
import { m } from "./paraglide/messages.js";

const KEY = Symbol("connection");

/** App.svelte owns the one monitor; the Players page hands it its event stream. */
export function setConnection(monitor: ConnectionMonitor): void {
  setContext(KEY, monitor);
}
export function getConnection(): ConnectionMonitor | undefined {
  return getContext<ConnectionMonitor | undefined>(KEY);
}

/** Each notice's icon, shared by the banner and the Status page's verdict. */
export const NOTICE_ICONS: Record<NoticeKind, IconName> = {
  phone_offline: "offline",
  restarting: "refresh",
  away: "server",
  phone_network: "offline",
  internet_down: "globe",
  yoto_unreachable: "cloud",
  sign_in: "key",
  live_link_down: "stream",
  unconfirmed: "alert",
  checking: "refresh",
};

/** Notices say "this computer" on a computer and "this phone" on a phone or tablet. */
const computer = (): boolean => thisDevice() === "computer";

export function noticeTitle(notice: ConnectionNotice): string {
  switch (notice.kind) {
    case "phone_offline":
      return computer() ? m.conn_computer_offline_title() : m.conn_phone_offline_title();
    case "restarting":
      return m.conn_restarting_title();
    case "away":
      return m.conn_away_title();
    case "phone_network":
      return computer() ? m.conn_computer_network_title() : m.conn_phone_network_title();
    case "internet_down":
      return m.conn_internet_title();
    case "yoto_unreachable":
      return m.conn_yoto_title();
    case "sign_in":
      return m.conn_sign_in_title();
    case "live_link_down":
      return m.conn_live_title();
    case "unconfirmed":
      return m.conn_unconfirmed_title();
    case "checking":
      return m.conn_checking_title();
  }
}

function awayBody(away: string, link: Link): string {
  const body = computer()
    ? away === "vpn"
      ? m.conn_away_body_vpn_computer()
      : m.conn_away_body_home_computer()
    : away === "vpn"
      ? m.conn_away_body_vpn()
      : m.conn_away_body_home();
  return link === "cellular" ? `${m.conn_away_mobile()} ${body}` : body;
}

export function noticeBody(notice: ConnectionNotice, away: string, link: Link): string {
  switch (notice.kind) {
    case "phone_offline":
      return computer() ? m.conn_computer_offline_body() : m.conn_phone_offline_body();
    case "restarting":
      return m.conn_restarting_body();
    case "away":
      return awayBody(away, link);
    case "phone_network":
      return computer() ? m.conn_computer_network_body() : m.conn_phone_network_body();
    case "internet_down":
      return m.conn_internet_body();
    case "yoto_unreachable":
      return notice.detail === "dns" ? m.conn_yoto_dns_body() : m.conn_yoto_body();
    case "sign_in":
      return notice.grant === "studio"
        ? m.conn_sign_in_studio_body()
        : m.conn_sign_in_players_body();
    case "live_link_down":
      return m.conn_live_body();
    case "unconfirmed":
      return m.conn_unconfirmed_body();
    case "checking":
      return m.conn_checking_body();
  }
}

/** The Status page's steps to try for each notice; empty when there is nothing to do. */
export function noticeSteps(notice: ConnectionNotice, away: string): string[] {
  switch (notice.kind) {
    case "phone_offline":
      return [
        m.conn_step_airplane(),
        computer() ? m.conn_step_join_computer() : m.conn_step_join(),
      ];
    case "away":
      return [
        away === "vpn" ? m.conn_step_home_vpn() : m.conn_step_home_wifi(),
        m.conn_step_server_on(),
      ];
    case "phone_network":
      return [
        m.conn_step_login_page(),
        computer() ? m.conn_step_other_network_computer() : m.conn_step_other_network(),
      ];
    case "internet_down":
      return [m.conn_step_router_lights(), m.conn_step_router_restart(), m.conn_step_provider()];
    case "yoto_unreachable":
      return notice.detail === "dns"
        ? [m.conn_step_router_restart(), m.conn_step_router_dns()]
        : [m.conn_step_wait_yoto()];
    case "sign_in":
      return [m.conn_step_sign_in()];
    case "live_link_down":
      return [m.conn_step_wait_live(), m.conn_step_restart_kb()];
    case "unconfirmed":
      return [m.conn_step_check_now(), m.conn_step_turn_on_checks()];
    default:
      return [];
  }
}

/** What still works while this notice lasts; empty when the notice already says it. */
export function noticeStillWorks(notice: ConnectionNotice): string {
  switch (notice.kind) {
    case "phone_offline":
    case "away":
    case "phone_network":
      return m.conn_works_players();
    case "internet_down":
    case "yoto_unreachable":
      return m.conn_works_outside();
    case "live_link_down":
      return m.conn_works_live();
    default:
      return "";
  }
}
