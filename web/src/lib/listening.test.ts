import { afterEach, describe, expect, it, vi } from "vitest";
import {
  decodeListeningReport,
  getListeningReport,
  ListeningError,
  saveReviewCards,
  saveTotalsDays,
} from "./listening";
import {
  addDays,
  daysIn,
  formatRange,
  periodOf,
  shader,
  stepPeriod,
  timeText,
  weekColumns,
  weekday,
} from "./listening-period";
import { scopeQuery } from "./listening-scope";

const report = {
  timezone: "Europe/Amsterdam",
  today: "2026-12-08",
  first: "2026-12-02",
  last: "2026-12-08",
  running: true,
  tracked_from: "",
  milliseconds: 0,
  days_counted: 7,
  days_listened: 0,
  average_ms: 0,
  days_in_a_row: 0,
  row_running: false,
  chapters: 0,
  cards: 0,
  sessions: 0,
  finished: 0,
  first_plays: false,
  rows_covered: false,
  days: [],
  top_day: null,
  top_week: null,
  top_month: null,
  previous: null,
  played: [],
  hours: Array.from({ length: 24 }, () => 0),
  players: [],
  repeats: [],
  calendar: [],
};

afterEach(() => vi.unstubAllGlobals());

describe("listening client", () => {
  it("accepts a report and refuses a broken one", () => {
    expect(decodeListeningReport(report)).toEqual(report);
    for (const wrong of [
      { hours: [] },
      { today: "8 December" },
      { milliseconds: -1 },
      { played: null },
      { top_day: {} },
    ]) {
      expect(() => decodeListeningReport({ ...report, ...wrong })).toThrow();
    }
  });

  it("asks for one period and one scope", async () => {
    const fetch = vi.fn<(url: string, options?: RequestInit) => Promise<Response>>(() =>
      Promise.resolve(Response.json(report)),
    );
    vi.stubGlobal("fetch", fetch);
    await getListeningReport({});
    await getListeningReport({
      first: "2026-12-01",
      last: "2026-12-31",
      kind: "month",
      ...scopeQuery("player:a b"),
    });
    await getListeningReport({
      first: "2026-12-01",
      last: "2026-12-31",
      ...scopeQuery("listener:4"),
    });
    expect(fetch.mock.calls.map(([url]) => url)).toEqual([
      "/api/v1/listening/report?",
      "/api/v1/listening/report?first_day=2026-12-01&last_day=2026-12-31&kind=month&player=a+b",
      "/api/v1/listening/report?first_day=2026-12-01&last_day=2026-12-31&listener=4",
    ]);
  });

  it("changes one setting at a time and keeps the server's reason", async () => {
    const view = {
      settings: { totals_days: 400, week: [], month: [], year: ["when"] },
      history_days: 365,
      default_days: 1095,
    };
    const fetch = vi.fn<(url: string, options: RequestInit) => Promise<Response>>(() =>
      Promise.resolve(Response.json(view)),
    );
    vi.stubGlobal("fetch", fetch);
    expect((await saveTotalsDays(400, 1095, true)).settings.totals_days).toBe(400);
    await saveReviewCards("year", ["when"]);
    expect(
      fetch.mock.calls.map(([, options]) => JSON.parse(String(options.body)) as unknown),
    ).toEqual([
      { totals_days: 400, expected_days: 1095, confirm_shortening: true, kind: "", cards: [] },
      {
        totals_days: 0,
        expected_days: 0,
        confirm_shortening: false,
        kind: "year",
        cards: ["when"],
      },
    ]);
    vi.stubGlobal("fetch", () =>
      Promise.resolve(Response.json({ error: "listening_settings_changed" }, { status: 409 })),
    );
    await expect(saveTotalsDays(1, 2, true)).rejects.toEqual(
      new ListeningError("listening_settings_changed"),
    );
  });
});

describe("periods", () => {
  it("steps by the same length, or by the calendar", () => {
    expect(periodOf("days7", "2026-12-08")).toEqual({ first: "2026-12-02", last: "2026-12-08" });
    expect(stepPeriod("days7", { first: "2026-12-02", last: "2026-12-08" }, -1)).toEqual({
      first: "2026-11-25",
      last: "2026-12-01",
    });
    expect(daysIn(periodOf("days30", "2026-12-08"))).toBe(30);
    expect(stepPeriod("month", { first: "2026-03-01", last: "2026-03-31" }, -1)).toEqual({
      first: "2026-02-01",
      last: "2026-02-28",
    });
    expect(stepPeriod("month", { first: "2026-12-01", last: "2026-12-31" }, 1)).toEqual({
      first: "2027-01-01",
      last: "2027-01-31",
    });
    expect(stepPeriod("year", { first: "2024-01-01", last: "2024-12-31" }, -1)).toEqual({
      first: "2023-01-01",
      last: "2023-12-31",
    });
  });

  it("is not moved by a clock change", () => {
    expect(addDays("2026-10-24", 2)).toBe("2026-10-26");
    expect(daysIn({ first: "2026-03-28", last: "2026-03-30" })).toBe(3);
    expect(formatRange({ first: "2026-11-30", last: "2026-12-06" }, undefined, "en-US")).toContain(
      "Nov 30",
    );
  });

  it("lays weeks out from Monday", () => {
    expect(weekday("2026-12-07")).toBe(0);
    const weeks = weekColumns({ first: "2026-12-02", last: "2026-12-08" });
    expect(weeks).toEqual([
      ["", "", "2026-12-02", "2026-12-03", "2026-12-04", "2026-12-05", "2026-12-06"],
      ["2026-12-07", "2026-12-08", "", "", "", "", ""],
    ]);
  });

  it("shades by quartile, so one long day does not pale the rest", () => {
    const shade = shader([0, 10, 20, 30, 40, 50, 60, 70, 5000]);
    expect([0, 10, 30, 50, 70, 5000].map(shade)).toEqual([0, 1, 2, 3, 4, 4]);
    expect(shader([])(0)).toBe(0);
  });

  it("writes time three ways", () => {
    expect(timeText(498 * 60000)).toBe("8 h 18 min");
    expect(timeText(498 * 60000, "minutes")).toBe("498 min");
    expect(timeText(498 * 60000, "days")).toBe("0 d 8 h 18 min");
    expect(timeText(59 * 60000)).toBe("59 min");
    expect(timeText(360 * 60000)).toBe("6 h");
    expect(timeText(0)).toBe("0 min");
  });
});
