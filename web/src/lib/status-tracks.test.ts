import { describe, expect, it } from "vitest";
import type {
  PlayerList,
  PlayerView,
  Report,
  Result,
  SystemStatus,
  Verdict,
} from "./api/types.gen";
import { INITIAL_PHONE, type ConnectionNotice, type NoticeKind } from "./connection";
import { noticeStillWorks, noticeSteps } from "./connection-text";
import { m } from "./paraglide/messages.js";
import { phoneLines, serverLines, type Line, type ServerEvidence } from "./status-tracks";

const NOW = new Date(2026, 10, 17, 20, 30).getTime();
const EARLIER = new Date(2026, 10, 17, 20, 14).getTime();

function verdict(cause = "", extra: Partial<Verdict> = {}): Verdict {
  return {
    state: cause ? "problem" : "ok",
    cause,
    detail: "",
    grant: "",
    since: EARLIER,
    checked_at: EARLIER,
    ...extra,
  };
}

function row(kind: string, status: string): Result {
  return {
    kind,
    host: `${kind}.example`,
    status,
    checked_at: EARLIER,
    last_success_at: 0,
    latency_ms: 0,
  };
}

function report(results: Result[], enabled = true): Report {
  return {
    config: {
      enabled,
      interval_minutes: 15,
      resolvers: ["1.1.1.1"],
      notices: false,
      quiet_start: 22,
      quiet_end: 7,
      away: "home",
    },
    results,
    running: false,
    next_check_at: 0,
    manual_after: 0,
    notice: "",
    notice_at: 0,
    address: "",
    address_changed_at: 0,
  };
}

function fleet(sessions: string[], heard = 0): PlayerList {
  return {
    status: "ready",
    players: sessions.map(
      (s, i) => ({ id: `p${i}`, mqtt_session: s, last_message_at: heard }) as PlayerView,
    ),
  };
}

const STATUS: SystemStatus = {
  ready: true,
  storage: "ok",
  web: "ok",
  authentication: "none",
  account: "ok",
  studio_account: "not_required",
  needs_admin: false,
};

function evidence(patch: Partial<ServerEvidence> = {}): ServerEvidence {
  return {
    verdict: verdict(),
    report: report([]),
    players: fleet(["connected"]),
    status: STATUS,
    ...patch,
  };
}

const byKey = (lines: Line[], key: string) => lines.find((l) => l.key === key);
const state = (lines: Line[], key: string) => byKey(lines, key)?.state;

describe("phone track lines", () => {
  it("names the network, the reach and the latest outside check", () => {
    const lines = phoneLines(
      { ...INITIAL_PHONE, link: "cellular" },
      { result: "ok", at: EARLIER },
      NOW,
    );
    expect(lines.map((l) => [l.key, l.state])).toEqual([
      ["network", "ok"],
      ["reach", "ok"],
      ["outside", "ok"],
    ]);
    expect(lines[0]?.value).toBe(m.track_cellular());
  });

  it("says what it can't tell, and marks what failed", () => {
    expect(
      phoneLines(INITIAL_PHONE, { result: "unknown", at: 0 }, NOW).map((l) => l.state),
    ).toEqual(["ok", "ok", "unknown"]);
    const away = phoneLines(
      { ...INITIAL_PHONE, reach: "failing" },
      { result: "failed", at: EARLIER },
      NOW,
    );
    expect(away.map((l) => l.state)).toEqual(["ok", "error", "error"]);
    const offline = phoneLines(
      { ...INITIAL_PHONE, online: false },
      { result: "ok", at: EARLIER },
      NOW,
    );
    expect(offline.map((l) => l.value)).toEqual([
      m.track_offline(),
      m.track_yes(),
      m.track_no_network(),
    ]);
    expect(
      state(phoneLines(INITIAL_PHONE, { result: "failed", at: EARLIER }, NOW), "outside"),
    ).toBe("warn");
    expect(
      state(
        phoneLines({ ...INITIAL_PHONE, restarting: true }, { result: "checking", at: 0 }, NOW),
        "reach",
      ),
    ).toBe("busy");
  });
});

describe("server track lines", () => {
  it("is all ticks when everything answers", () => {
    const lines = serverLines(
      evidence({
        report: report([
          row("resolver", "reachable"),
          row("api", "reachable"),
          row("broker", "reachable"),
        ]),
        players: fleet(["connected"], EARLIER),
      }),
      NOW,
    );
    expect(lines.map((l) => [l.key, l.state])).toEqual([
      ["internet", "ok"],
      ["yoto", "ok"],
      ["players-grant", "ok"],
      ["live", "ok"],
      ["heard", "info"],
    ]);
  });

  it("follows the verdict first, so it agrees with the banner", () => {
    const down = serverLines(
      evidence({
        verdict: verdict("internet_down"),
        report: report([row("resolver", "reachable")]),
      }),
      NOW,
    );
    expect([state(down, "internet"), state(down, "yoto"), state(down, "live")]).toEqual([
      "error",
      "unknown",
      "unknown",
    ]);
    const yoto = serverLines(
      evidence({
        verdict: verdict("yoto_unreachable", { detail: "dns" }),
        report: report([row("api", "reachable")]),
      }),
      NOW,
    );
    expect(state(yoto, "yoto")).toBe("warn");
    expect(byKey(yoto, "yoto")?.value).toContain(m.track_yoto_dns_since({ time: "" }).trim());
    expect(state(yoto, "live")).toBe("unknown");
    const live = serverLines(
      evidence({ verdict: verdict("live_link_down"), players: fleet(["connected"]) }),
      NOW,
    );
    expect(state(live, "live")).toBe("warn");
  });

  it("shows a failed round as a warning until the verdict confirms it", () => {
    const lines = serverLines(
      evidence({
        report: report([
          row("resolver", "dns_failed"),
          row("api", "tcp_failed"),
          row("broker", "blocked"),
        ]),
      }),
      NOW,
    );
    expect([state(lines, "internet"), state(lines, "yoto")]).toEqual(["warn", "warn"]);
    const some = serverLines(
      evidence({ report: report([row("api", "reachable"), row("broker", "tcp_failed")]) }),
      NOW,
    );
    expect(byKey(some, "yoto")?.value).toBe(m.track_some_failed());
  });

  it("says when nothing has been checked or checks are off", () => {
    expect(byKey(serverLines(evidence(), NOW), "internet")?.value).toBe(m.track_not_checked());
    expect(
      byKey(serverLines(evidence({ report: report([], false) }), NOW), "internet")?.value,
    ).toBe(m.track_checks_off());
    expect(state(serverLines(evidence({ report: null, verdict: null }), NOW), "yoto")).toBe(
      "unknown",
    );
  });

  it("shows each sign-in, Studio's only where Studio runs", () => {
    const status = { ...STATUS, account: "not_linked", studio_account: "needs_sign_in" };
    const lines = serverLines(evidence({ status }), NOW);
    expect([state(lines, "players-grant"), state(lines, "studio-grant")]).toEqual([
      "unknown",
      "error",
    ]);
    const asked = serverLines(evidence({ verdict: verdict("sign_in", { grant: "players" }) }), NOW);
    expect(state(asked, "players-grant")).toBe("error");
    expect(byKey(asked, "studio-grant")).toBeUndefined();
  });

  it("counts the live link per player and skips the heard line without players", () => {
    const some = serverLines(
      evidence({ players: fleet(["connected", "disconnected", "connected"]) }),
      NOW,
    );
    expect(byKey(some, "live")?.value).toBe(m.track_live_some({ connected: 2, total: 3 }));
    expect(state(serverLines(evidence({ players: fleet(["disconnected"]) }), NOW), "live")).toBe(
      "warn",
    );
    const none = serverLines(evidence({ players: fleet([]) }), NOW);
    expect(byKey(none, "live")?.value).toBe(m.track_no_players());
    expect(byKey(none, "heard")).toBeUndefined();
    expect(
      byKey(serverLines(evidence({ players: fleet(["connected"]) }), NOW), "heard")?.value,
    ).toBe(m.track_heard_none());
  });
});

describe("steps to try", () => {
  const notice = (kind: NoticeKind, detail = ""): ConnectionNotice => ({
    kind,
    track: "server",
    tone: "warn",
    detail,
    grant: "",
    since: 0,
  });

  it("gives every problem something to try, and transient states nothing", () => {
    const kinds: NoticeKind[] = [
      "phone_offline",
      "away",
      "phone_network",
      "internet_down",
      "yoto_unreachable",
      "sign_in",
      "live_link_down",
      "unconfirmed",
    ];
    for (const kind of kinds) expect(noticeSteps(notice(kind), "home").length).toBeGreaterThan(0);
    expect(noticeSteps(notice("checking"), "home")).toEqual([]);
    expect(noticeSteps(notice("restarting"), "home")).toEqual([]);
  });

  it("follows the household's away setting and the DNS variant", () => {
    expect(noticeSteps(notice("away"), "vpn")[0]).toBe(m.conn_step_home_vpn());
    expect(noticeSteps(notice("away"), "home")[0]).toBe(m.conn_step_home_wifi());
    expect(noticeSteps(notice("yoto_unreachable", "dns"), "home")).toContain(
      m.conn_step_router_dns(),
    );
  });

  it("says what still works only where the notice doesn't", () => {
    expect(noticeStillWorks(notice("internet_down"))).toBe(m.conn_works_outside());
    expect(noticeStillWorks(notice("away"))).toBe(m.conn_works_players());
    expect(noticeStillWorks(notice("sign_in"))).toBe("");
  });
});
