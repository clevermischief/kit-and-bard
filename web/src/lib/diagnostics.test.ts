import { describe, expect, it } from "vitest";
import { decodeReport } from "./diagnostics";

function report() {
  return {
    config: {
      enabled: true,
      interval_minutes: 15,
      resolvers: ["1.1.1.1", "8.8.8.8", "9.9.9.9"],
      notices: false,
      quiet_start: 0,
      quiet_end: 0,
      away: "home",
    },
    results: [
      {
        kind: "broker",
        host: "broker.example",
        status: "reachable",
        checked_at: 1000,
        last_success_at: 1000,
        latency_ms: 12,
      },
    ],
    running: false,
    next_check_at: 2000,
    manual_after: 1060,
    notice: "",
    notice_at: 0,
    address: "",
    address_changed_at: 0,
  };
}

describe("diagnostics boundary", () => {
  it("preserves unknown and historical evidence", () => {
    expect(decodeReport(report()).results[0]?.last_success_at).toBe(1000);
    expect(decodeReport({ ...report(), results: [] }).results).toEqual([]);
  });
  it("rejects malformed metadata and credential-bearing endpoints", () => {
    for (const patch of [
      { results: null },
      { running: "yes" },
      { notice: "raw error" },
      { manual_after: -1 },
      { config: { ...report().config, interval_minutes: 4 } },
      { results: [{ ...report().results[0], host: "https://broker.example?token=secret" }] },
      { results: [{ ...report().results[0], status: "raw error" }] },
    ]) {
      expect(() => decodeReport({ ...report(), ...patch })).toThrow();
    }
  });
  it("accepts the address check and keeps the away wording strict", () => {
    const web = {
      kind: "web",
      host: "1.1.1.1",
      status: "http_failed",
      checked_at: 1000,
      last_success_at: 0,
      latency_ms: 40,
    };
    const decoded = decodeReport({
      ...report(),
      results: [web],
      address: "8.8.4.4",
      address_changed_at: 900,
      config: { ...report().config, away: "vpn" },
    });
    expect(decoded.results[0]?.kind).toBe("web");
    expect(decoded.address).toBe("8.8.4.4");
    expect(decoded.config.away).toBe("vpn");
    for (const patch of [
      { address: "<script>" },
      { address: "8.8.4.4 x" },
      { config: { ...report().config, away: "tunnel" } },
      { address_changed_at: -1 },
    ]) {
      expect(() => decodeReport({ ...report(), ...patch })).toThrow();
    }
  });
});
