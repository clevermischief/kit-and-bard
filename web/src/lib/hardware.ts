import { validCardID } from "./card-id";
import { record } from "./api";
import { savedHeadphoneLimit } from "./headphone-limit";
import type {
  HardwareAlarmDraft,
  HardwareAlarm,
  HardwareChange,
  HardwareView,
} from "./api/types.gen";

export class HardwareError extends Error {
  constructor(readonly kind: string) {
    super(kind);
  }
}

export const alarmSounds = ["4OD25", "b0Teo", "5IUN7", "5WsQg", "5rJ03", "hCIKn", "2QnKe", "j07m0"];

export function hardwareInteger(value: unknown, max = 8640000000000000): number {
  if (typeof value !== "number" || !Number.isSafeInteger(value) || value < 0 || value > max)
    throw new Error("invalid_response");
  return value;
}
const integer = hardwareInteger;

function clock(value: unknown): string {
  if (typeof value !== "string" || !/^([01][0-9]|2[0-3]):[0-5][0-9]$/.test(value))
    throw new Error("invalid_response");
  return value;
}

function flag(value: unknown): boolean {
  if (typeof value !== "boolean") throw new Error("invalid_response");
  return value;
}

export function decodeAlarm(value: unknown, index: number): HardwareAlarm {
  const row = record(value);
  if (row["index"] !== index) throw new Error("invalid_response");
  const editable = flag(row["editable"]);
  if (!editable)
    return {
      index,
      editable,
      setting: { days: [], time: "", sound: "", volume: 0, enabled: false },
    };
  const a = record(row["setting"]);
  if (
    !Array.isArray(a["days"]) ||
    a["days"].length !== 7 ||
    typeof a["sound"] !== "string" ||
    !validCardID(a["sound"])
  )
    throw new Error("invalid_response");
  return {
    index,
    editable,
    copyable: row["copyable"] === true,
    setting: {
      days: a["days"].map(flag),
      time: clock(a["time"]),
      sound: a["sound"],
      volume: integer(a["volume"], 16),
      enabled: flag(a["enabled"]),
    },
  };
}

export function decodeHardware(value: unknown, player: string): HardwareView {
  const row = record(value);
  if (
    row["player_id"] !== player ||
    typeof row["revision"] !== "string" ||
    !/^[a-f0-9]{64}$/.test(row["revision"]) ||
    !Array.isArray(row["alarms"]) ||
    row["alarms"].length > 100
  )
    throw new Error("invalid_response");
  const alarms = row["alarms"].map(decodeAlarm);
  const supported = flag(row["alarms_supported"]);
  if (!supported && alarms.length) throw new Error("invalid_response");
  return {
    player_id: player,
    revision: row["revision"],
    read_at: integer(row["read_at"], 8640000000000000),
    ...undoStatus(row),
    day_max: row["day_max"] === null ? null : integer(row["day_max"], 16),
    night_max: row["night_max"] === null ? null : integer(row["night_max"], 16),
    day_starts: row["day_starts"] === null ? null : clock(row["day_starts"]),
    night_starts: row["night_starts"] === null ? null : clock(row["night_starts"]),
    headphone_volume_limited: savedHeadphoneLimit(row["headphone_volume_limited"]),
    alarms_supported: supported,
    alarms,
  };
}

function undoStatus(row: Record<string, unknown>): Pick<HardwareView, "undo_status" | "undo_at"> {
  const undo = row["undo_status"] ?? "";
  if (
    typeof undo !== "string" ||
    !["", "none", "available", "changed", "unconfirmed", "unavailable"].includes(undo)
  )
    throw new Error("invalid_response");
  return { undo_status: undo, undo_at: integer(row["undo_at"] ?? 0) };
}

export function hardwareFailure(value: unknown): HardwareError {
  const kind = record(value)["error"];
  return new HardwareError(
    typeof kind === "string" &&
      [
        "hardware_changed",
        "hardware_save_uncertain",
        "invalid_hardware_settings",
        "hardware_scope_missing",
        "hardware_sign_in_required",
      ].includes(kind)
      ? kind
      : "hardware_unavailable",
  );
}

export async function hardwareRequest(
  player: string,
  signal: AbortSignal,
  change?: HardwareChange,
): Promise<HardwareView> {
  const response = await fetch(
    `/api/v1/players/${encodeURIComponent(player)}/hardware`,
    change === undefined
      ? {
          credentials: "same-origin",
          cache: "no-store",
          signal,
        }
      : {
          method: "PUT",
          credentials: "same-origin",
          cache: "no-store",
          signal,
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(change),
        },
  );
  const value: unknown = await response.json();
  if (!response.ok) {
    const kind = record(value)["error"];
    throw new HardwareError(
      typeof kind === "string" &&
        [
          "hardware_changed",
          "hardware_save_uncertain",
          "invalid_hardware_settings",
          "hardware_scope_missing",
          "hardware_sign_in_required",
        ].includes(kind)
        ? kind
        : "hardware_unavailable",
    );
  }
  return decodeHardware(value, player);
}

export function newAlarm(): HardwareAlarmDraft {
  return {
    days: [true, true, true, true, true, false, false],
    time: "07:00",
    sound: "4OD25",
    volume: 4,
    enabled: false,
  };
}
