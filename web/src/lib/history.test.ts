import { describe, expect, it } from "vitest";
import {
  decodeHistory,
  groupByDay,
  historyPageQuery,
  historyQuery,
  playedTitle,
  rangeDates,
  relativeDay,
} from "./history";
import { pathForTab, tabFromPath } from "./navigation";

const entry = {
  id: "entry",
  player_id: "p",
  player_name: "Shelf",
  card_id: "CardA",
  card_title: "Story",
  chapter_key: "c",
  track_key: "t",
  chapter_title: "Chapter",
  track_title: "Track",
  started_at: 1000,
  ended_at: 2000,
  inspectable: true,
};

describe("history boundary", () => {
  it("rejects malformed intervals and unsafe Inspector IDs", () => {
    // Rows from a server without artwork decode with empty art.
    expect(decodeHistory({ entries: [entry], next: "" }).entries).toEqual([
      { ...entry, cover_url: "", icon_url: "", chapter_label: "" },
    ]);
    const art = {
      cover_url: "/api/v1/artwork/" + "a".repeat(64) + "/tile1",
      icon_url: "https://media-secure-v2.api.yotoplay.com/icons/abcdefgh",
      chapter_label: "1",
      stream_track: true,
    };
    expect(decodeHistory({ entries: [{ ...entry, ...art }], next: "" }).entries).toEqual([
      { ...entry, ...art },
    ]);
    for (const change of [
      { ended_at: 999 },
      { started_at: null },
      { card_id: "../../secret" },
      { inspectable: "true" },
      { stream_track: "true" },
      { cover_url: "https://example.com/cover.png" },
      { icon_url: "javascript:alert(1)" },
      { chapter_label: "a\nb" },
      { chapter_label: "x".repeat(17) },
    ]) {
      expect(() => decodeHistory({ entries: [{ ...entry, ...change }], next: "" })).toThrow();
    }
    expect(() => decodeHistory({ entries: Array(101).fill(entry), next: "" })).toThrow();
  });
  it("sends full local calendar dates as UTC instants", () => {
    const query = new URLSearchParams(historyQuery("2026-10-25", "2026-10-25", "p", "1000:entry"));
    expect(new Date(query.get("from") ?? "").getDate()).toBe(25);
    expect(new Date(query.get("to") ?? "").getDate()).toBe(26);
    expect(query.get("player")).toBe("p");
    expect(query.get("cursor")).toBe("1000:entry");
    expect(tabFromPath("/activity")).toBe("activity");
    expect(tabFromPath("/history")).toBeNull();
    expect(tabFromPath("/status")).toBeNull();
    expect(pathForTab("status")).toBe("/settings/status");
    expect(pathForTab("activity")).toBe("/activity");
  });
  it("preserves search across paging and encodes it without query injection", () => {
    const query = new URLSearchParams(historyQuery("", "", "p", "1000:entry", "  Café & forest  "));
    expect(query.get("search")).toBe("Café & forest");
    expect(query.get("cursor")).toBe("1000:entry");
    expect([...query.keys()]).toEqual(["player", "cursor", "search"]);
    expect(new URLSearchParams(historyQuery("", "", "", "", "  ")).has("search")).toBe(false);
    const older = new URLSearchParams(historyPageQuery(query.toString(), "999:older"));
    expect(older.get("search")).toBe("Café & forest");
    expect(older.get("cursor")).toBe("999:older");
  });
});

describe("activity grouping", () => {
  const now = new Date(2026, 9, 30, 20, 0);
  it("builds inclusive quick ranges ending today", () => {
    expect(rangeDates("today", now)).toEqual({ from: "2026-10-30", to: "2026-10-30" });
    expect(rangeDates("week", now)).toEqual({ from: "2026-10-24", to: "2026-10-30" });
    expect(rangeDates("month", now)).toEqual({ from: "2026-10-01", to: "2026-10-30" });
  });

  it("groups by local start day in order and names recent days", () => {
    const at = (d: number, h: number) => ({ started_at: new Date(2026, 9, d, h).getTime() });
    const groups = groupByDay([at(30, 19), at(30, 8), at(29, 20), at(27, 9)]);
    expect(groups.map((g) => [g.day, g.entries.length])).toEqual([
      ["2026-10-30", 2],
      ["2026-10-29", 1],
      ["2026-10-27", 1],
    ]);
    expect(groups.map((g) => relativeDay(g.day, now))).toEqual(["today", "yesterday", ""]);
  });
});

describe("played title", () => {
  it("shows a repeated chapter and track once, the longer of the two", () => {
    expect(playedTitle("The Moon", "The Moon")).toBe("The Moon");
    expect(playedTitle("The Moon", " the moon ")).toBe("The Moon");
    expect(playedTitle("The Moon", "1. The Moon")).toBe("1. The Moon");
    expect(playedTitle("1. The Moon", "The Moon")).toBe("1. The Moon");
  });
  it("keeps two different titles and copes with a missing one", () => {
    expect(playedTitle("The Moon", "Part two")).toBe("The Moon · Part two");
    expect(playedTitle("The Moon", "")).toBe("The Moon");
    expect(playedTitle("", "Part two")).toBe("Part two");
    expect(playedTitle("", "")).toBe("");
  });
});
