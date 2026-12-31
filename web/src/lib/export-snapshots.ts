import { record } from "./api";
import type { ExportManifest, OwnerSnapshot, Selection } from "./api/types.gen";

type Boundaries = Pick<
  ExportManifest,
  "consistency" | "snapshot_started_at" | "snapshot_completed_at" | "owner_snapshots"
>;

function timestamp(value: unknown): number {
  if (typeof value !== "number" || !Number.isSafeInteger(value) || value < 0)
    throw new Error("invalid_response");
  return value;
}

export function decodeSnapshotBoundaries(
  row: Record<string, unknown>,
  selection: Selection,
): Boundaries {
  const snapshot_started_at = timestamp(row["snapshot_started_at"]),
    snapshot_completed_at = timestamp(row["snapshot_completed_at"]);
  if (snapshot_completed_at < snapshot_started_at) throw new Error("invalid_response");
  const consistency = row["consistency"];
  if (
    consistency === "single-household-sqlite-read-transaction" &&
    row["owner_snapshots"] === undefined
  ) {
    return { consistency, snapshot_started_at, snapshot_completed_at };
  }
  if (
    consistency !== "independent-owner-sqlite-read-transactions" ||
    !Array.isArray(row["owner_snapshots"]) ||
    row["owner_snapshots"].length > 2
  )
    throw new Error("invalid_response");
  const required = new Set<string>();
  if (selection.sections.some((id) => id.startsWith("players."))) required.add("players");
  if (
    selection.sections.some(
      (id) =>
        id.startsWith("shared.") ||
        ["players.history", "players.bookmarks", "players.remember_settings"].includes(id),
    )
  )
    required.add("shared");
  const owner_snapshots: OwnerSnapshot[] = row["owner_snapshots"].map((value: unknown) => {
    const boundary = record(value),
      owner = boundary["owner"];
    if (typeof owner !== "string" || !required.delete(owner)) throw new Error("invalid_response");
    const started_at = timestamp(boundary["started_at"]),
      completed_at = timestamp(boundary["completed_at"]);
    if (
      started_at < snapshot_started_at ||
      completed_at < started_at ||
      completed_at > snapshot_completed_at
    )
      throw new Error("invalid_response");
    return { owner, started_at, completed_at };
  });
  if (required.size !== 0) throw new Error("invalid_response");
  return { consistency, snapshot_started_at, snapshot_completed_at, owner_snapshots };
}
