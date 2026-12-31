import { describe, expect, it, vi, afterEach } from "vitest";
import { decodeSummary, getSummary, exportHistory, reportQuery } from "./history-report";

const summary = {
  milliseconds: 60000,
  sources: [],
  play_sends: [],
  days: [{ date: "2026-10-27", milliseconds: 60000 }],
  cards: [{ card_id: "CardA", card_title: "Story", inspectable: true, milliseconds: 60000 }],
};
afterEach(() => vi.unstubAllGlobals());

describe("history reports", () => {
  it("rejects unsafe card links, negative time, inconsistent totals and malformed days", () => {
    expect(decodeSummary(summary)).toEqual(summary);
    for (const change of [
      { milliseconds: -1 },
      { milliseconds: 60001 },
      { days: [{ date: "bad", milliseconds: 60000 }] },
      { cards: [{ ...summary.cards[0], card_id: "../../private" }] },
      { cards: Array(11).fill(summary.cards[0]) },
    ]) {
      expect(() => decodeSummary({ ...summary, ...change })).toThrow();
    }
  });
  it("retains applied filters but removes page cursors and supplies the local time zone", () => {
    const query = new URLSearchParams(reportQuery("from=x&to=y&player=p&cursor=123:abc"));
    expect(query.get("player")).toBe("p");
    expect(query.get("from")).toBe("x");
    expect(query.get("to")).toBe("y");
    expect(query.has("cursor")).toBe(false);
    expect(query.get("timezone")).toBe(Intl.DateTimeFormat().resolvedOptions().timeZone);
  });
  it("requests complete summaries and CSV without retries and preserves server limits", async () => {
    const fetch = vi
      .fn()
      .mockResolvedValueOnce(new Response(JSON.stringify(summary)))
      .mockResolvedValueOnce(
        new Response("player_id,player_name\n", {
          headers: { "Content-Type": "text/csv; charset=utf-8" },
        }),
      )
      .mockResolvedValueOnce(new Response("", { status: 413 }));
    vi.stubGlobal("fetch", fetch);
    const signal = new AbortController().signal;
    expect(await getSummary("player=p", signal)).toEqual(summary);
    expect(await (await exportHistory("player=p", signal)).text()).toBe("player_id,player_name\n");
    await expect(exportHistory("player=p", signal)).rejects.toThrow("history_report_too_large");
    expect(fetch).toHaveBeenCalledTimes(3);
    expect(fetch.mock.calls[0]?.[0]).toContain("/history/summary?player=p&timezone=");
    expect(fetch.mock.calls[1]?.[0]).toContain("/history/export.csv?player=p&timezone=");
  });
});
