import { describe, expect, it } from "vitest";
import type { PlayerView } from "./api/types.gen";
import { aboveLimit, dayNightState, decodeDayNight } from "./day-night";
import { volumeLimitLabel } from "./player-presentation";

const schedule = { day_max: 16, night_max: 11, day_starts: "07:00", night_starts: "19:30" };
const player = (changes: Partial<PlayerView>) =>
  ({
    connection: "online",
    day_mode: true,
    volume_max: null,
    day_night: schedule,
    ...changes,
  }) as PlayerView;

describe("day and night on the tile", () => {
  it("shows a restrictive maximum in the quick view and distinguishes a saved maximum", () => {
    expect(volumeLimitLabel(player({ volume_max: 0, day_mode: null }))).toBe("Max 0");
    expect(volumeLimitLabel(player({ volume_max: 8, day_mode: false }))).toBe("Max 8");
    expect(volumeLimitLabel(player({ day_mode: false }))).toBe("Saved max 11");
    expect(volumeLimitLabel(player({}))).toBe("");
    expect(volumeLimitLabel(player({ day_mode: null }))).toBe("");
    expect(volumeLimitLabel(player({ connection: "offline", volume_max: 8 }))).toBe("");
  });

  it("names the mode, the limit in force and the next switch", () => {
    expect(dayNightState(player({}))).toEqual({
      mode: "day",
      max: 16,
      nextAt: "19:30",
      nextMax: 11,
    });
    expect(dayNightState(player({ day_mode: false }))).toEqual({
      mode: "night",
      max: 11,
      nextAt: "07:00",
      nextMax: 16,
    });
  });

  it("prefers the player's own report of the limit to the saved one", () => {
    expect(dayNightState(player({ day_mode: false, volume_max: 8 }))?.max).toBe(8);
  });

  it("shows the mode alone before the settings are read", () => {
    expect(dayNightState(player({ day_night: null, volume_max: 9 }))).toEqual({
      mode: "day",
      max: 9,
      nextAt: null,
      nextMax: null,
    });
    expect(dayNightState(player({ day_night: null }))?.max).toBeNull();
  });

  it("says nothing for a player that is off or has not reported its mode", () => {
    expect(dayNightState(player({ connection: "offline" }))).toBeNull();
    expect(dayNightState(player({ day_mode: null }))).toBeNull();
  });

  it("marks levels above the limit in force", () => {
    const night = dayNightState(player({ day_mode: false }));
    expect(aboveLimit(11, night)).toBe(false);
    expect(aboveLimit(12, night)).toBe(true);
    expect(aboveLimit(16, null)).toBe(false);
    expect(aboveLimit(16, dayNightState(player({ day_night: null })))).toBe(false);
  });
});

describe("decoding the day and night fields", () => {
  it("reads them, and treats a server without them as unknown", () => {
    expect(
      decodeDayNight(
        { volume_max: 11, day_mode: false, day_night: { ...schedule, extra: 1 } },
        true,
      ),
    ).toEqual({ volume_max: 11, day_mode: false, day_night: schedule });
    expect(decodeDayNight({}, true)).toEqual({ volume_max: null, day_mode: null, day_night: null });
    expect(
      decodeDayNight(
        { day_night: { day_max: null, night_max: 4, day_starts: null, night_starts: "20:15" } },
        false,
      ).day_night?.night_starts,
    ).toBe("20:15");
  });

  it("rejects values the player cannot have", () => {
    for (const row of [
      { volume_max: 17 },
      { volume_max: 2.5 },
      { day_mode: 1 },
      { day_night: [] },
      { day_night: { day_max: -1 } },
      { day_night: { day_starts: "24:00" } },
      { day_night: { night_starts: "7:00" } },
    ]) {
      expect(() => decodeDayNight(row, true)).toThrow("invalid_response");
    }
    expect(() => decodeDayNight({ volume_max: 8 }, false)).toThrow("invalid_response");
    expect(() => decodeDayNight({ day_mode: true }, false)).toThrow("invalid_response");
  });
});
