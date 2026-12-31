import { describe, expect, it } from "vitest";
import { clockValue, decodeChannel, decodeNotifications, minutesOf } from "./notifications";

const channel = {
  id: 1,
  kind: "ntfy",
  name: "Family",
  enabled: true,
  events: ["battery_evening"],
  host: "ntfy.example.test:8080",
  has_token: true,
  endpoint_id: "",
  revision: 2,
  last_status: "sent",
  last_at: 1800000000000,
};
const settings = {
  quiet_start: 21,
  quiet_end: 7,
  battery: { enabled: true, threshold: 30, evening: 1140, morning: 420, levels: [25, 10, 5] },
};

describe("notifications", () => {
  it("decodes the settings view", () => {
    const view = decodeNotifications({
      settings,
      channels: [channel],
      events: ["battery_evening", "battery_morning", "system"],
      push_key: "BKey",
    });
    expect(view.push_key).toBe("BKey");
    expect(view.channels[0]?.host).toBe("ntfy.example.test:8080");
    expect(view.settings.battery.evening).toBe(1140);
    expect(view.settings.battery.levels).toEqual([25, 10, 5]);
  });

  it("decodes a phone's push channel", () => {
    const phone = decodeChannel({
      ...channel,
      kind: "webpush",
      host: "fcm.googleapis.com",
      has_token: false,
      endpoint_id: "ab12",
      last_status: "gone",
    });
    expect(phone.endpoint_id).toBe("ab12");
  });

  it("rejects unknown kinds, events and statuses", () => {
    expect(() => decodeChannel({ ...channel, kind: "email" })).toThrow();
    expect(() => decodeChannel({ ...channel, events: ["listening"] })).toThrow();
    expect(() => decodeChannel({ ...channel, last_status: "<b>" })).toThrow();
    expect(() =>
      decodeNotifications({ settings: { ...settings, quiet_start: 24 }, channels: [], events: [] }),
    ).toThrow();
    for (const levels of [[0], [100], [10, 10], [1, 2, 3, 4, 5, 6]]) {
      expect(() =>
        decodeNotifications({
          settings: { ...settings, battery: { ...settings.battery, levels } },
          channels: [],
          events: [],
        }),
      ).toThrow();
    }
  });

  it("converts clock times", () => {
    expect(clockValue(7 * 60 + 5)).toBe("07:05");
    expect(minutesOf("19:30")).toBe(1170);
    expect(minutesOf("24:00")).toBeNull();
  });
});
