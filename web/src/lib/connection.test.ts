import { describe, expect, it } from "vitest";
import type { HealthReport } from "./api/types.gen";
import {
  chipFor,
  hideable,
  INITIAL_PHONE,
  linkOf,
  noticeFor,
  noticeKey,
  outsideURL,
  type PhoneTrack,
} from "./connection";

function server(
  state: string,
  cause = "",
  extra: Partial<HealthReport["verdict"]> = {},
): HealthReport {
  return {
    verdict: { state, cause, detail: "", grant: "", since: 5, checked_at: 9, ...extra },
    resolvers: ["1.1.1.1"],
    away: "home",
  };
}

function phone(patch: Partial<PhoneTrack>): PhoneTrack {
  return { ...INITIAL_PHONE, ...patch };
}

describe("connection notices", () => {
  it("is quiet when both tracks are fine", () => {
    expect(noticeFor(INITIAL_PHONE, server("ok"))).toBeNull();
    expect(chipFor(INITIAL_PHONE, server("ok"))).toEqual({ phone: "ok", server: "ok" });
    expect(chipFor(INITIAL_PHONE, null)).toEqual({ phone: "ok", server: "unknown" });
  });

  it("puts the phone track first and marks the server unknown past it", () => {
    const down = server("problem", "internet_down");
    expect(noticeFor(phone({ online: false }), down)?.kind).toBe("phone_offline");
    expect(chipFor(phone({ online: false }), down)).toEqual({ phone: "error", server: "unknown" });
    expect(noticeFor(phone({ reach: "failing", internet: "ok" }), down)?.kind).toBe("away");
    expect(noticeFor(phone({ reach: "failing", internet: "failed" }), down)?.kind).toBe(
      "phone_network",
    );
  });

  it("says nothing while the outside check runs, and keeps the last verdict in the grace period", () => {
    const down = server("problem", "yoto_unreachable");
    expect(noticeFor(phone({ reach: "failing", internet: "checking" }), down)).toBeNull();
    expect(chipFor(phone({ reach: "failing", internet: "checking" }), down)).toEqual({
      phone: "busy",
      server: "unknown",
    });
    expect(noticeFor(phone({ reach: "lost" }), down)?.kind).toBe("yoto_unreachable");
  });

  it("shows a restart as a spinner on the server half", () => {
    expect(noticeFor(phone({ restarting: true }), null)?.kind).toBe("restarting");
    expect(chipFor(phone({ restarting: true }), null)).toEqual({ phone: "ok", server: "busy" });
  });

  it("maps server causes to tones and ignores unknown ones", () => {
    expect(noticeFor(INITIAL_PHONE, server("problem", "internet_down"))?.tone).toBe("error");
    expect(
      noticeFor(INITIAL_PHONE, server("problem", "sign_in", { grant: "studio" })),
    ).toMatchObject({ tone: "error", grant: "studio" });
    expect(noticeFor(INITIAL_PHONE, server("problem", "live_link_down"))?.tone).toBe("warn");
    expect(chipFor(INITIAL_PHONE, server("problem", "yoto_unreachable"))).toEqual({
      phone: "ok",
      server: "warn",
    });
    expect(chipFor(INITIAL_PHONE, server("checking"))).toEqual({ phone: "ok", server: "busy" });
    expect(noticeFor(INITIAL_PHONE, server("problem", "something_new"))).toBeNull();
  });

  it("hides per problem and never hides transient states", () => {
    const yoto = noticeFor(INITIAL_PHONE, server("problem", "yoto_unreachable"));
    const later = noticeFor(INITIAL_PHONE, server("problem", "yoto_unreachable", { since: 99 }));
    expect(yoto && later && noticeKey(yoto) !== noticeKey(later)).toBe(true);
    const checking = noticeFor(INITIAL_PHONE, server("checking"));
    expect(checking && hideable(checking)).toBe(false);
    expect(yoto && hideable(yoto)).toBe(true);
  });

  it("reads the browser's connection type and builds outside addresses", () => {
    expect(linkOf("cellular")).toBe("cellular");
    expect(linkOf("bluetooth")).toBe("unknown");
    expect(linkOf(undefined)).toBe("unknown");
    expect(outsideURL("1.1.1.1")).toBe("https://1.1.1.1/");
    expect(outsideURL("2606:4700:4700::1111")).toBe("https://[2606:4700:4700::1111]/");
  });
});
