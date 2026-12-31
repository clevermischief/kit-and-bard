import { record } from "./api";
import type {
  BatteryConditions,
  BatteryConfig,
  BatteryReport,
  BatterySample,
  BatterySummary,
} from "./api/types.gen";

function integer(value: unknown, min = 0, max = Number.MAX_SAFE_INTEGER): number {
  if (typeof value !== "number" || !Number.isSafeInteger(value) || value < min || value > max)
    throw new Error("invalid_response");
  return value;
}

function flag(value: unknown): boolean {
  if (typeof value !== "boolean") throw new Error("invalid_response");
  return value;
}

function text(value: unknown, max = 256): string {
  if (typeof value !== "string" || value.length > max) throw new Error("invalid_response");
  return value;
}

function nullablePercent(value: unknown): number | null {
  return value === null ? null : integer(value, 0, 100);
}

export function decodeBatteryConfig(value: unknown): BatteryConfig {
  const row = record(value);
  return {
    revision: integer(row["revision"], 1),
    enabled: flag(row["enabled"]),
    retention_days: integer(row["retention_days"], 1, 3650),
    card_context: flag(row["card_context"]),
  };
}

const maybeFlag = (value: unknown): boolean | null =>
  value === null || value === undefined ? null : flag(value);
const maybeInteger = (value: unknown, max: number): number | null =>
  value === null || value === undefined ? null : integer(value, 0, max);

/** What else was using power at a reading; absent from an older server means unknown. */
export function decodeConditions(value: unknown): BatteryConditions {
  const row = value === undefined ? {} : record(value);
  return {
    day_mode: maybeFlag(row["day_mode"]),
    streaming: maybeFlag(row["streaming"]),
    sleep_timer: maybeFlag(row["sleep_timer"]),
    headphones: maybeFlag(row["headphones"]),
    bluetooth: maybeFlag(row["bluetooth"]),
    nightlight: maybeFlag(row["nightlight"]),
    day_bright: maybeInteger(row["day_bright"], 255),
    night_bright: maybeInteger(row["night_bright"], 255),
    dim_timeout: maybeInteger(row["dim_timeout"], 86400),
    shutdown_timeout: maybeInteger(row["shutdown_timeout"], 86400),
    conditions_at: row["conditions_at"] === undefined ? 0 : integer(row["conditions_at"]),
  };
}

export function decodeBatterySample(value: unknown): BatterySample {
  const row = record(value);
  const sample = {
    player_id: text(row["player_id"], 128),
    session_id: text(row["session_id"]),
    at: integer(row["at"], 1),
    battery: nullablePercent(row["battery"]),
    volume: nullablePercent(row["volume"]),
    charging: row["charging"] === null ? null : flag(row["charging"]),
    battery_at: integer(row["battery_at"]),
    charging_at: integer(row["charging_at"]),
    volume_at: integer(row["volume_at"]),
    card_id: text(row["card_id"], 32),
    card_title: text(row["card_title"], 512),
    playback: text(row["playback"], 16),
    card_at: integer(row["card_at"]),
    playback_at: integer(row["playback_at"]),
    gap_before: flag(row["gap_before"]),
    conditions: decodeConditions(row["conditions"]),
  };
  if (
    !sample.player_id ||
    !sample.session_id ||
    !["", "playing", "paused", "stopped"].includes(sample.playback)
  )
    throw new Error("invalid_response");
  for (const [value, at] of [
    [sample.battery, sample.battery_at],
    [sample.charging, sample.charging_at],
    [sample.volume, sample.volume_at],
  ] as const) {
    if ((value === null) !== (at === 0) || at > sample.at) throw new Error("invalid_response");
  }
  if (
    sample.conditions.conditions_at > sample.at ||
    sample.card_at > sample.at ||
    sample.playback_at > sample.at ||
    (sample.card_id === "") !== (sample.card_at === 0)
  )
    throw new Error("invalid_response");
  return sample;
}

function decodeSummary(value: unknown): BatterySummary {
  const row = record(value);
  return {
    samples: integer(row["samples"], 0, 50000),
    battery_readings: integer(row["battery_readings"], 0, 50000),
    charging_readings: integer(row["charging_readings"], 0, 50000),
    paired_observation_ms: integer(row["paired_observation_ms"]),
    uncovered_ms: integer(row["uncovered_ms"]),
    gaps: integer(row["gaps"], 0, 50000),
  };
}

export function decodeBatteryReport(value: unknown, player: string): BatteryReport {
  const row = record(value);
  if (!Array.isArray(row["samples"]) || row["samples"].length > 50000)
    throw new Error("invalid_response");
  const samples = row["samples"].map(decodeBatterySample);
  const from = integer(row["from"]),
    to = integer(row["to"], from + 1);
  if (
    samples.some(
      (sample, i) =>
        sample.player_id !== player ||
        sample.at < from ||
        sample.at >= to ||
        (i > 0 && sample.at < (samples[i - 1]?.at ?? 0)),
    )
  )
    throw new Error("invalid_response");
  return {
    config: decodeBatteryConfig(row["config"]),
    samples,
    summary: decodeSummary(row["summary"]),
    from,
    to,
  };
}

async function responseJSON(response: Response): Promise<unknown> {
  if (!response.ok)
    throw new Error(
      response.status === 413 ? "battery_report_too_large" : "battery_request_failed",
    );
  const value: unknown = await response.json();
  return value;
}

export async function getBatteryConfig(signal: AbortSignal): Promise<BatteryConfig> {
  return decodeBatteryConfig(
    await responseJSON(
      await fetch("/api/v1/battery/settings", {
        credentials: "same-origin",
        cache: "no-store",
        signal,
      }),
    ),
  );
}

export async function saveBatteryConfig(
  config: BatteryConfig,
  confirm: boolean,
  signal: AbortSignal,
): Promise<BatteryConfig> {
  return decodeBatteryConfig(
    await responseJSON(
      await fetch("/api/v1/battery/settings", {
        method: "PUT",
        credentials: "same-origin",
        cache: "no-store",
        signal,
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ config, confirm_shortening: confirm }),
      }),
    ),
  );
}

export async function getBatteryReport(
  player: string,
  hours: number,
  signal: AbortSignal,
): Promise<BatteryReport> {
  const now = Date.now();
  const query = new URLSearchParams({ from: String(now - hours * 3600000), to: String(now) });
  return decodeBatteryReport(
    await responseJSON(
      await fetch(`/api/v1/players/${encodeURIComponent(player)}/battery?${query}`, {
        credentials: "same-origin",
        cache: "no-store",
        signal,
      }),
    ),
    player,
  );
}
