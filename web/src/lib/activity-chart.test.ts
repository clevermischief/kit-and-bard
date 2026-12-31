import { describe, expect, it } from "vitest";
import type { DailySession, Entry } from "./api/types.gen";
import {
  bandLayout,
  chartBlocks,
  entryAt,
  hourBands,
  minuteY,
  weekDays,
  zonedClock,
} from "./activity-chart";

const at = (iso: string) => Date.parse(iso);
function entry(id: string, player: string, start: string, end: string): Entry {
  return {
    id,
    player_id: player,
    player_name: player,
    card_id: "Card",
    card_title: "Story",
    chapter_key: "1",
    track_key: "1",
    chapter_title: id,
    track_title: "",
    started_at: at(start),
    ended_at: at(end),
    inspectable: false,
    cover_url: "",
    icon_url: "",
    chapter_label: "",
  };
}
function row(id: string, entries: Entry[]): DailySession {
  return {
    day: "",
    session: {
      id,
      source: "physical",
      started_at: entries[0]?.started_at ?? 0,
      ended_at: entries.at(-1)?.ended_at ?? 0,
      entries,
    },
  };
}

describe("activity week chart", () => {
  it("lists the seven days ending on the last one, oldest first", () => {
    expect(weekDays("2026-03-02")).toEqual([
      "2026-02-24",
      "2026-02-25",
      "2026-02-26",
      "2026-02-27",
      "2026-02-28",
      "2026-03-01",
      "2026-03-02",
    ]);
  });

  it("reads the day and minute in the household time zone", () => {
    expect(zonedClock("Europe/Berlin")(at("2026-11-21T23:30:00Z"))).toEqual({
      day: "2026-11-22",
      minute: 30,
    });
  });

  it("places sessions by day and player lane and splits one that crosses midnight", () => {
    const days = weekDays("2026-11-22");
    const rows = [
      row("a", [entry("a1", "red", "2026-11-22T07:10:00Z", "2026-11-22T07:40:00Z")]),
      row("b", [entry("b1", "blue", "2026-11-21T23:30:00Z", "2026-11-22T00:30:00Z")]),
      row("c", [entry("c1", "gone", "2026-11-22T09:00:00Z", "2026-11-22T09:30:00Z")]),
      row("d", [entry("d1", "red", "2026-11-01T09:00:00Z", "2026-11-01T09:30:00Z")]),
    ];
    const blocks = chartBlocks(rows, days, ["red", "blue"], "UTC");
    expect(
      blocks.map(({ key, day, lane, start, end }) => ({ key, day, lane, start, end })),
    ).toEqual([
      { key: "a:0", day: "2026-11-22", lane: 0, start: 430, end: 460 },
      { key: "b:0", day: "2026-11-21", lane: 1, start: 1410, end: 1440 },
      { key: "b:1", day: "2026-11-22", lane: 1, start: 0, end: 30 },
    ]);
    expect(blocks[2]?.startMs).toBe(at("2026-11-22T00:00:00Z"));
  });

  it("keeps hours with listening, folds quiet hours between them and drops them at the ends", () => {
    const rows = [
      row("a", [entry("a1", "red", "2026-11-22T07:10:00Z", "2026-11-22T08:00:00Z")]),
      row("b", [entry("b1", "red", "2026-11-22T18:30:00Z", "2026-11-22T20:15:00Z")]),
    ];
    const bands = hourBands(chartBlocks(rows, weekDays("2026-11-22"), ["red"], "UTC"));
    expect(bands).toEqual([
      { kind: "hours", from: 7, to: 8 },
      { kind: "quiet", from: 8, to: 18 },
      { kind: "hours", from: 18, to: 21 },
    ]);
    const { tops, height } = bandLayout(bands, 40, 12);
    expect(tops).toEqual([0, 40, 52]);
    expect(height).toBe(172);
    expect(minuteY(7 * 60 + 30, bands, tops, 40, 12)).toBe(20);
    expect(minuteY(8 * 60, bands, tops, 40, 12)).toBe(40);
    expect(minuteY(12 * 60, bands, tops, 40, 12)).toBe(46);
    expect(minuteY(19 * 60, bands, tops, 40, 12)).toBe(92);
    expect(hourBands([])).toEqual([]);
  });

  it("finds the chapter playing at a moment", () => {
    const entries = [
      entry("one", "red", "2026-11-22T07:00:00Z", "2026-11-22T07:10:00Z"),
      entry("two", "red", "2026-11-22T07:10:00Z", "2026-11-22T07:20:00Z"),
    ];
    expect(entryAt(entries, at("2026-11-22T07:12:00Z"))?.id).toBe("two");
    expect(entryAt(entries, at("2026-11-22T07:10:00Z"))?.id).toBe("two");
    expect(entryAt(entries, at("2026-11-22T06:00:00Z"))).toBeUndefined();
  });

  it("shows one session block across a short pause with chapter labels only during playback", () => {
    const entries = [
      entry("one", "red", "2026-11-22T07:00:00Z", "2026-11-22T07:10:00Z"),
      entry("two", "red", "2026-11-22T07:11:15Z", "2026-11-22T07:20:00Z"),
    ];
    const blocks = chartBlocks([row("a", entries)], weekDays("2026-11-22"), ["red"], "UTC");
    expect(blocks).toHaveLength(1);
    expect(entryAt(entries, at("2026-11-22T07:10:30Z"))).toBeUndefined();
    expect(entryAt(entries, at("2026-11-22T07:12:00Z"))?.id).toBe("two");
  });
});
