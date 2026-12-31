import { describe, expect, it } from "vitest";
import { decodeCopy, decodeUndo } from "./hardware-workflows";

const alarm = {
  days: [true, false, false, false, false, false, false],
  time: "07:00",
  sound: "4OD25",
  volume: 2,
  enabled: false,
};
function plan() {
  return {
    token: "a".repeat(64),
    source_id: "a",
    target_id: "b",
    added: [alarm],
    duplicates: 0,
    overlaps: 0,
    existing: 0,
    unknown: 0,
  };
}
function undo() {
  return {
    token: "b".repeat(64),
    player_id: "a",
    changed_fields: ["maxVolumeLimit"],
    saved_at: 1000,
    restore: {
      player_id: "a",
      revision: "c".repeat(64),
      read_at: 2000,
      day_max: 8,
      night_max: null,
      day_starts: null,
      night_starts: null,
      alarms_supported: true,
      alarms: [],
    },
  };
}
describe("hardware workflow contracts", () => {
  it("preserves exact targets, enabled state and no-op duplicate previews", () => {
    expect(decodeCopy(plan(), "a", "b").added[0]?.enabled).toBe(false);
    expect(decodeCopy({ ...plan(), added: [], token: "", duplicates: 1 }, "a", "b").token).toBe("");
  });
  it("rejects wrong targets, raw tokens and invalid alarms", () => {
    for (const patch of [
      { target_id: "other" },
      { token: "raw-secret" },
      { added: [], token: "a".repeat(64) },
      { duplicates: -1 },
      { added: [{ ...alarm, sound: "not/a-card" }] },
    ])
      expect(() => decodeCopy({ ...plan(), ...patch }, "a", "b")).toThrow();
  });
  it("limits undo previews to modeled fields for the same player", () => {
    expect(decodeUndo(undo(), "a").restore.day_max).toBe(8);
    for (const patch of [
      { player_id: "other" },
      { changed_fields: ["token"] },
      { changed_fields: ["alarms", "alarms"] },
      { saved_at: -1 },
    ])
      expect(() => decodeUndo({ ...undo(), ...patch }, "a")).toThrow();
  });
});
