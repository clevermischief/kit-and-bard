import { describe, expect, it } from "vitest";
import { decodeHealth } from "./health";

function report() {
  return {
    verdict: {
      state: "problem",
      cause: "yoto_unreachable",
      detail: "dns",
      grant: "",
      since: 10,
      checked_at: 20,
    },
    resolvers: ["1.1.1.1", "2606:4700:4700::1111"],
    away: "vpn",
  };
}

describe("health boundary", () => {
  it("decodes a verdict", () => {
    expect(decodeHealth(report())).toEqual(report());
  });

  it("rejects anything outside the contract", () => {
    for (const patch of [
      { resolvers: [] },
      { resolvers: ["https://1.1.1.1"] },
      { resolvers: ["1", "2", "3", "4", "5"] },
      { away: "tunnel" },
      { verdict: { ...report().verdict, state: "raw error" } },
      { verdict: { ...report().verdict, cause: "token expired" } },
      { verdict: { ...report().verdict, since: -1 } },
      { verdict: { ...report().verdict, grant: "admin" } },
      { verdict: null },
    ]) {
      expect(() => decodeHealth({ ...report(), ...patch })).toThrow();
    }
  });
});
