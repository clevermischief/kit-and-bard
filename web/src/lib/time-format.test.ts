import { describe, expect, it } from "vitest";
import { clockTime, momentText } from "./time-format";

describe("clockTime", () => {
  it("writes a routine time as the locale writes times of day", () => {
    expect(clockTime("19:30", "en-US")).toMatch(/^7:30\sPM$/);
    expect(clockTime("07:05", "en-GB")).toBe("07:05");
  });

  it("returns anything that is not a time of day unchanged", () => {
    for (const value of ["", "7pm", "24:00", "12:60"])
      expect(clockTime(value, "en-US")).toBe(value);
  });
});

describe("momentText", () => {
  it("writes today's moments as a time and older ones with the date", () => {
    const now = new Date(2026, 10, 17, 21, 0).getTime();
    expect(momentText(new Date(2026, 10, 17, 20, 14).getTime(), now, "en-US")).toMatch(
      /^8:14\sPM$/,
    );
    expect(momentText(new Date(2026, 10, 16, 20, 14).getTime(), now, "en-US")).toMatch(
      /^Nov 16, 2026,? 8:14\sPM$/,
    );
  });
});
