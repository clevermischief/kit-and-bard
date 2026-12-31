import { record } from "./api";
import { decodeAlarm, decodeHardware, hardwareFailure, hardwareInteger } from "./hardware";
import type { HardwareCopyPreview, HardwareUndoPreview, HardwareView } from "./api/types.gen";

function token(value: unknown, empty = false): string {
  if (typeof value !== "string" || (!/^[a-f0-9]{64}$/.test(value) && !(empty && value === "")))
    throw new Error("invalid_response");
  return value;
}

export function decodeCopy(value: unknown, source: string, target: string): HardwareCopyPreview {
  const row = record(value);
  if (
    row["source_id"] !== source ||
    row["target_id"] !== target ||
    source === target ||
    !Array.isArray(row["added"]) ||
    row["added"].length > 32
  )
    throw new Error("invalid_response");
  const added = row["added"].map(
    (setting: unknown, index: number) =>
      decodeAlarm({ index, editable: true, setting }, index).setting,
  );
  const plan = token(row["token"], added.length === 0);
  if ((added.length === 0) !== (plan === "")) throw new Error("invalid_response");
  return {
    token: plan,
    source_id: source,
    target_id: target,
    added,
    duplicates: hardwareInteger(row["duplicates"], 32),
    overlaps: hardwareInteger(row["overlaps"], 32),
    existing: hardwareInteger(row["existing"], 100),
    unknown: hardwareInteger(row["unknown"], 100),
  };
}

export function decodeUndo(value: unknown, player: string): HardwareUndoPreview {
  const row = record(value);
  if (
    row["player_id"] !== player ||
    !Array.isArray(row["changed_fields"]) ||
    row["changed_fields"].length < 1 ||
    row["changed_fields"].length > 5
  )
    throw new Error("invalid_response");
  const fields = row["changed_fields"].map((key: unknown) => {
    if (
      typeof key !== "string" ||
      !["maxVolumeLimit", "nightMaxVolumeLimit", "dayTime", "nightTime", "alarms"].includes(key)
    )
      throw new Error("invalid_response");
    return key;
  });
  if (new Set(fields).size !== fields.length) throw new Error("invalid_response");
  return {
    token: token(row["token"]),
    player_id: player,
    changed_fields: fields,
    restore: decodeHardware(row["restore"], player),
    saved_at: hardwareInteger(row["saved_at"]),
  };
}

async function workflow(
  player: string,
  path: string,
  body: unknown,
  signal: AbortSignal,
): Promise<unknown> {
  const response = await fetch(`/api/v1/players/${encodeURIComponent(player)}/${path}`, {
    method: "POST",
    credentials: "same-origin",
    cache: "no-store",
    signal,
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  const value: unknown = await response.json();
  if (!response.ok) throw hardwareFailure(value);
  return value;
}

export async function previewCopy(
  view: HardwareView,
  target: string,
  indices: number[],
  signal: AbortSignal,
): Promise<HardwareCopyPreview> {
  return decodeCopy(
    await workflow(
      view.player_id,
      "alarms/copy/preview",
      { revision: view.revision, target_id: target, indices },
      signal,
    ),
    view.player_id,
    target,
  );
}
export async function applyCopy(
  plan: HardwareCopyPreview,
  signal: AbortSignal,
): Promise<HardwareView> {
  return decodeHardware(
    await workflow(
      plan.source_id,
      "alarms/copy/apply",
      { target_id: plan.target_id, token: plan.token },
      signal,
    ),
    plan.target_id,
  );
}
export async function previewUndo(
  view: HardwareView,
  signal: AbortSignal,
): Promise<HardwareUndoPreview> {
  return decodeUndo(
    await workflow(view.player_id, "hardware/undo/preview", { revision: view.revision }, signal),
    view.player_id,
  );
}
export async function applyUndo(
  plan: HardwareUndoPreview,
  signal: AbortSignal,
): Promise<HardwareView> {
  return decodeHardware(
    await workflow(plan.player_id, "hardware/undo/apply", { token: plan.token }, signal),
    plan.player_id,
  );
}
