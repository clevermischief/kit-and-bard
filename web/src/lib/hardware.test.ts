import { describe, expect, it } from "vitest";
import { decodeHardware, newAlarm } from "./hardware";

function view() {
  return {
    player_id: "p",
    revision: "a".repeat(64),
    read_at: 1000,
    day_max: 16,
    night_max: 0,
    day_starts: "07:00",
    night_starts: "19:30",
    alarms_supported: true,
    alarms: [
      {
        index: 0,
        editable: true,
        setting: {
          days: [true, true, true, true, true, false, false],
          time: "07:10",
          sound: "4OD25",
          volume: 4,
          enabled: false,
        },
      },
    ],
  };
}

describe("hardware settings boundary", () => {
  it("preserves zero, missing capabilities and alarm order", () => {
    expect(decodeHardware(view(), "p").night_max).toBe(0);
    expect(
      decodeHardware({ ...view(), night_max: null, night_starts: null }, "p").night_max,
    ).toBeNull();
    expect(decodeHardware(view(), "p").alarms[0]?.setting.enabled).toBe(false);
  });
  it("rejects wrong targets and malformed config projections", () => {
    for (const patch of [
      { player_id: "another" },
      { revision: "private body" },
      { day_max: 17 },
      { night_max: "0" },
      { day_starts: "24:00" },
      { alarms_supported: false },
      { alarms: [{ ...view().alarms[0], index: 2 }] },
      {
        alarms: [
          {
            index: 0,
            editable: true,
            setting: { ...view().alarms[0]?.setting, sound: "raw-private" },
          },
        ],
      },
    ]) {
      expect(() => decodeHardware({ ...view(), ...patch }, "p")).toThrow();
    }
  });
  it("keeps unsupported alarms opaque and starts new alarms disabled", () => {
    const parsed = decodeHardware(
      {
        ...view(),
        alarms: [{ index: 0, editable: false, setting: { private: "must not display" } }],
      },
      "p",
    );
    expect(parsed.alarms[0]?.setting.sound).toBe("");
    expect(newAlarm().enabled).toBe(false);
  });
});
