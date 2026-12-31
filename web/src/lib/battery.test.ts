import { afterEach, describe, expect, it, vi } from "vitest";
import {
  decodeBatteryConfig,
  decodeBatteryReport,
  decodeBatterySample,
  getBatteryReport,
  saveBatteryConfig,
} from "./battery";
import type { BatteryReport, BatterySample } from "./api/types.gen";

afterEach(() => vi.unstubAllGlobals());

const config = { revision: 1, enabled: true, retention_days: 365, card_context: false };
function sample(at = 1000000): BatterySample {
  return {
    player_id: "p",
    session_id: "one",
    at,
    battery: 0,
    charging: false,
    volume: null,
    battery_at: at,
    charging_at: at,
    volume_at: 0,
    card_id: "",
    card_title: "",
    playback: "",
    card_at: 0,
    playback_at: 0,
    gap_before: false,
    conditions: {
      day_mode: null,
      streaming: null,
      sleep_timer: null,
      headphones: null,
      bluetooth: null,
      nightlight: null,
      day_bright: null,
      night_bright: null,
      dim_timeout: null,
      shutdown_timeout: null,
      conditions_at: 0,
    },
  };
}
function report(): BatteryReport {
  return {
    config,
    from: 900000,
    to: 2000000,
    samples: [sample()],
    summary: {
      samples: 1,
      battery_readings: 1,
      charging_readings: 1,
      gaps: 0,
      paired_observation_ms: 0,
      uncovered_ms: 1100000,
    },
  };
}

describe("battery evidence boundaries", () => {
  it("preserves zero, false and unknown and rejects false field clocks", () => {
    expect(decodeBatterySample(sample())).toMatchObject({
      battery: 0,
      charging: false,
      volume: null,
    });
    for (const patch of [
      { battery: 101 },
      { battery: "0" },
      { charging: 0 },
      { battery_at: 0 },
      { volume_at: 1000000 },
      { card_at: 3000000 },
    ]) {
      expect(() => decodeBatterySample({ ...sample(), ...patch })).toThrow();
    }
    for (const patch of [
      { retention_days: 0 },
      { retention_days: 3651 },
      { revision: 0 },
      { enabled: "true" },
    ]) {
      expect(() => decodeBatteryConfig({ ...config, ...patch })).toThrow();
    }
  });

  it("rejects other-player, out-of-range and unordered reports", () => {
    expect(decodeBatteryReport(report(), "p").samples).toHaveLength(1);
    expect(() => decodeBatteryReport(report(), "other")).toThrow();
    expect(() => decodeBatteryReport({ ...report(), samples: [sample(800000)] }, "p")).toThrow();
    expect(() =>
      decodeBatteryReport({ ...report(), samples: [sample(1100000), sample(1000000)] }, "p"),
    ).toThrow();
  });
  it("sends scoped reads and reviewed settings without extra player requests", async () => {
    const fetcher = vi.fn().mockResolvedValue(new Response(JSON.stringify(config)));
    vi.stubGlobal("fetch", fetcher);
    const controller = new AbortController();
    await saveBatteryConfig(config, true, controller.signal);
    expect(fetcher).toHaveBeenCalledWith(
      "/api/v1/battery/settings",
      expect.objectContaining({
        method: "PUT",
        body: JSON.stringify({ config, confirm_shortening: true }),
        signal: controller.signal,
      }),
    );
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response("{}", { status: 413 })));
    await expect(getBatteryReport("p", 36, controller.signal)).rejects.toThrow(
      "battery_report_too_large",
    );
  });
});
