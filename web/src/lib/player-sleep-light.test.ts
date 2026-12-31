import { afterEach, describe, expect, it, vi } from "vitest";
import { secondsUntil, lightColor } from "./player-sleep-light";

afterEach(() => vi.unstubAllEnvs());

describe("sleep and light input", () => {
  it("uses the next local clock occurrence and bounds timers to twelve hours", () => {
    const now = new Date(2026, 9, 26, 23, 45, 0);
    expect(secondsUntil("00:15", now)).toBe(1800);
    expect(secondsUntil("23:50", now)).toBe(300);
    expect(secondsUntil("11:45", now)).toBe(43200);
    expect(secondsUntil("11:46", now)).toBeNull();
    expect(secondsUntil("23:45", now)).toBeNull();
    expect(secondsUntil("24:00", now)).toBeNull();
    expect(secondsUntil("", now)).toBeNull();
  });

  it("accepts an explicit requested RGB colour, including off", () => {
    expect(lightColor("#ffb040")).toEqual({ r: 255, g: 176, b: 64 });
    expect(lightColor("#000000")).toEqual({ r: 0, g: 0, b: 0 });
    expect(lightColor("red")).toBeNull();
    expect(lightColor("#fff")).toBeNull();
  });

  it("reapplies the requested clock time after a daylight-saving transition", () => {
    vi.stubEnv("TZ", "Europe/Berlin");
    const now = new Date(2026, 2, 29, 20, 0, 0);
    expect(now.getTimezoneOffset()).toBe(-120);
    expect(secondsUntil("02:30", now)).toBe(6.5 * 3600);
    const beforeChange = new Date(2026, 2, 29, 0, 30, 0);
    expect(secondsUntil("03:30", beforeChange)).toBe(2 * 3600);
    expect(secondsUntil("02:30", beforeChange)).toBeNull();
    const firstAutumnHour = new Date("2026-10-25T02:45:00+02:00");
    expect(secondsUntil("02:30", firstAutumnHour)).toBe(45 * 60);
  });
});
