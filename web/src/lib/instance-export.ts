import { record } from "./api";
import { decodeSnapshotBoundaries } from "./export-snapshots";
import type {
  ExportCatalog,
  ExportManifest,
  ExportSection,
  ExportSectionManifest,
  Selection,
} from "./api/types.gen";

const maximumBytes = 16 << 20;

function integer(value: unknown, min = 0, max = Number.MAX_SAFE_INTEGER): number {
  if (typeof value !== "number" || !Number.isSafeInteger(value) || value < min || value > max)
    throw new Error("invalid_response");
  return value;
}

export function decodeCatalog(value: unknown): ExportCatalog {
  const row = record(value);
  if (
    row["format_version"] !== 1 ||
    !Array.isArray(row["sections"]) ||
    row["sections"].length > 20 ||
    !Array.isArray(row["enabled_modules"])
  )
    throw new Error("invalid_response");
  const enabled_modules = row["enabled_modules"].map((value: unknown) => {
    if (value !== "players" && value !== "shared") throw new Error("invalid_response");
    return value;
  });
  const sections: ExportSection[] = row["sections"].map((value: unknown) => {
    const section = record(value);
    const id = section["id"],
      module = section["module"],
      kind = section["kind"];
    if (
      typeof id !== "string" ||
      !sectionIDs.includes(id) ||
      (module !== "players" && module !== "shared") ||
      module !== id.split(".")[0] ||
      !enabled_modules.includes(module) ||
      (kind !== "settings" && kind !== "data")
    )
      throw new Error("invalid_response");
    return { id, module, kind };
  });
  if (
    new Set(sections.map((section) => section.id)).size !== sections.length ||
    new Set(enabled_modules).size !== enabled_modules.length
  )
    throw new Error("invalid_response");
  return { format_version: 1, enabled_modules, sections };
}

export const sectionIDs = [
  "players.settings",
  "shared.card_preferences",
  "players.remember_settings",
  "players.preferences",
  "players.diagnostics",
  "shared.library",
  "players.history",
  "players.bookmarks",
  "players.battery_settings",
  "players.battery",
  "players.listeners",
  "players.card_ratings",
  "players.api_keys",
  "players.listening_days",
  "players.listening_finishes",
];

export function sectionsFor(catalog: ExportCatalog, scope: string): ExportSection[] {
  return catalog.sections.filter((section) => scope === "combined" || section.kind === scope);
}

function sectionVersion(id: string, value: unknown): number {
  const version = integer(value, 1, 2);
  if (version === 2 && id !== "shared.card_preferences" && id !== "players.history")
    throw new Error("invalid_response");
  return version;
}

function decodeSection(value: unknown): ExportSectionManifest {
  const row = record(value);
  const id = row["id"],
    module = row["module"],
    kind = row["kind"],
    status = row["status"],
    sha256 = row["sha256"];
  if (
    typeof id !== "string" ||
    !sectionIDs.includes(id) ||
    (module !== "players" && module !== "shared") ||
    module !== id.split(".")[0] ||
    (kind !== "settings" && kind !== "data") ||
    (status !== "included" && status !== "not_selected") ||
    typeof sha256 !== "string" ||
    !/^(|[a-f0-9]{64})$/.test(sha256)
  )
    throw new Error("invalid_response");
  const schema_version = sectionVersion(id, row["schema_version"]);
  if (status === "included" && sha256.length !== 64) throw new Error("invalid_response");
  return {
    id,
    module,
    kind,
    status,
    sha256,
    schema_version,
    rows: integer(row["rows"], 0, 100000),
    bytes: integer(row["bytes"], 0, maximumBytes),
  };
}

export function decodeManifest(value: unknown, selection: Selection): ExportManifest {
  const row = record(value);
  if (
    row["format"] !== "kit-and-bard.instance-export" ||
    row["format_version"] !== 1 ||
    row["edition"] !== "community" ||
    row["household"] !== "default" ||
    row["scope"] !== selection.scope
  )
    throw new Error("invalid_response");
  if (
    !Array.isArray(row["sections"]) ||
    row["sections"].length > sectionIDs.length ||
    !Array.isArray(row["omissions"]) ||
    typeof row["app_version"] !== "string"
  )
    throw new Error("invalid_response");
  const sections = row["sections"].map(decodeSection);
  if (
    new Set(sections.map((s) => s.id)).size !== sections.length ||
    selection.sections.some((id) => !sections.some((section) => section.id === id)) ||
    sections.some((s) => (s.status === "included") !== selection.sections.includes(s.id))
  )
    throw new Error("invalid_response");
  const omissions = row["omissions"].map((value: unknown) => {
    if (typeof value !== "string" || value.length > 200) throw new Error("invalid_response");
    return value;
  });
  const catalog = decodeCatalog({
    format_version: 1,
    sections,
    enabled_modules: row["enabled_modules"],
  });
  return {
    format: row["format"],
    format_version: 1,
    app_version: row["app_version"],
    edition: "community",
    household: "default",
    scope: selection.scope,
    ...decodeSnapshotBoundaries(row, selection),
    enabled_modules: catalog.enabled_modules,
    sections,
    omissions,
  };
}

export async function getExportCatalog(signal: AbortSignal): Promise<ExportCatalog> {
  const response = await fetch("/api/v1/instance/export", {
    credentials: "same-origin",
    cache: "no-store",
    signal,
  });
  if (!response.ok) throw new Error("export_failed");
  const value: unknown = await response.json();
  return decodeCatalog(value);
}

async function boundedBlob(response: Response): Promise<Blob> {
  const reader = response.body?.getReader();
  if (!reader) throw new Error("export_failed");
  const chunks: BlobPart[] = [];
  let total = 0;
  try {
    while (true) {
      const part = await reader.read();
      if (part.done) break;
      total += part.value.byteLength;
      if (total > maximumBytes) throw new Error("export_too_large");
      chunks.push(part.value.slice());
    }
  } finally {
    await reader.cancel();
    reader.releaseLock();
  }
  return new Blob(chunks, { type: "application/json" });
}

export async function createExport(
  selection: Selection,
  signal: AbortSignal,
): Promise<{ blob: Blob; manifest: ExportManifest }> {
  const response = await fetch("/api/v1/instance/export", {
    method: "POST",
    credentials: "same-origin",
    cache: "no-store",
    signal,
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(selection),
  });
  if (!response.ok)
    throw new Error(
      response.status === 413
        ? "export_too_large"
        : response.status === 429
          ? "export_busy"
          : "export_failed",
    );
  const blob = await boundedBlob(response);
  const value: unknown = JSON.parse(await blob.text());
  const manifest = decodeManifest(record(value)["manifest"], selection);
  return { blob, manifest };
}
