import { describe, expect, it, vi, afterEach } from "vitest";
import { decodeRetention, saveRetention } from "./history-retention";

afterEach(() => vi.unstubAllGlobals());

describe("History retention boundary", () => {
  it("validates policy days and source", () => {
    expect(decodeRetention({ days: 30, source: "settings", fallback_days: 365 }).days).toBe(30);
    for (const days of [0, 3651, 1.5, "30", null]) {
      expect(() => decodeRetention({ days, source: "settings", fallback_days: 365 })).toThrow();
    }
    expect(() => decodeRetention({ days: 30, source: "unknown", fallback_days: 365 })).toThrow();
    expect(() => decodeRetention({ days: 30, source: "fallback", fallback_days: 365 })).toThrow();
  });

  it("sends the reviewed policy and explicit shortening confirmation", async () => {
    const expected = { days: 365, source: "fallback", fallback_days: 365 };
    const fetcher = vi
      .fn()
      .mockResolvedValue(
        new Response(JSON.stringify({ ...expected, days: 30, source: "settings" })),
      );
    vi.stubGlobal("fetch", fetcher);
    await saveRetention(expected, 30, true);
    expect(fetcher).toHaveBeenCalledWith(
      "/api/v1/history/retention",
      expect.objectContaining({
        method: "PUT",
        body: JSON.stringify({ days: 30, expected, confirm_shortening: true }),
      }),
    );
  });
});
