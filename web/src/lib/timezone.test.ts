import { describe, expect, it } from "vitest";
import { decodeTimezone } from "./timezone";

describe("household timezone", () => {
  it("decodes a choice or the server default", () => {
    expect(
      decodeTimezone({ timezone: "America/New_York", server: "UTC", server_set: true }),
    ).toEqual({ timezone: "America/New_York", server: "UTC", server_set: true });
    expect(
      decodeTimezone({ timezone: "", server: "Europe/London", server_set: false }).timezone,
    ).toBe("");
  });
  it("rejects names that are not zone names", () => {
    for (const row of [
      { timezone: "<b>", server: "UTC" },
      { timezone: "", server: "" },
      { timezone: "a".repeat(65), server: "UTC" },
      { timezone: 5, server: "UTC" },
    ]) {
      expect(() => decodeTimezone(row)).toThrow();
    }
  });
});
