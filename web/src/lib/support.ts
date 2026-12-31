import { record, request } from "./api";
import type {
  SupportDependency,
  SupportHelpers,
  SupportModuleVersion,
  SupportPlayerCapability,
  SupportSchemaVersion,
  SupportSummary,
} from "./api/types.gen";

function text(value: Record<string, unknown>, key: string): string {
  const field = value[key];
  if (typeof field !== "string") throw new Error("invalid_response");
  return field;
}

function flag(value: Record<string, unknown>, key: string): boolean {
  const field = value[key];
  if (typeof field !== "boolean") throw new Error("invalid_response");
  return field;
}

function int(value: Record<string, unknown>, key: string): number {
  const field = value[key];
  if (typeof field !== "number" || !Number.isSafeInteger(field)) {
    throw new Error("invalid_response");
  }
  return field;
}

function list<T>(
  value: Record<string, unknown>,
  key: string,
  parse: (row: Record<string, unknown>) => T,
): T[] {
  const field = value[key];
  if (!Array.isArray(field)) throw new Error("invalid_response");
  return field.map((entry: unknown) => parse(record(entry)));
}

function parseHelpers(raw: Record<string, unknown>): SupportHelpers {
  return {
    seven_zip: flag(raw, "seven_zip"),
    ffmpeg: flag(raw, "ffmpeg"),
    studio_media: flag(raw, "studio_media"),
    review_encoder: flag(raw, "review_encoder"),
  };
}

export async function getSupportSummary(signal?: AbortSignal): Promise<SupportSummary> {
  const value = await request("/api/v1/system/support", undefined, "GET", signal);
  return {
    version: text(value, "version"),
    edition: text(value, "edition"),
    license: text(value, "license"),
    source_url: text(value, "source_url"),
    modules: list<SupportModuleVersion>(value, "modules", (row) => ({
      module: text(row, "module"),
      version: text(row, "version"),
    })),
    platform: text(value, "platform"),
    go_version: text(value, "go_version"),
    auth_mode: text(value, "auth_mode"),
    https: flag(value, "https"),
    ready: flag(value, "ready"),
    storage: text(value, "storage"),
    storage_layout: text(value, "storage_layout"),
    schemas: list<SupportSchemaVersion>(value, "schemas", (row) => ({
      store: text(row, "store"),
      version: int(row, "version"),
    })),
    account: text(value, "account"),
    studio_account: text(value, "studio_account"),
    health_state: text(value, "health_state"),
    dependencies: list<SupportDependency>(value, "dependencies", (row) => ({
      kind: text(row, "kind"),
      status: text(row, "status"),
    })),
    helpers: parseHelpers(record(value["helpers"])),
    players: list<SupportPlayerCapability>(value, "players", (row) => ({
      model: text(row, "model"),
      firmware: text(row, "firmware"),
      connection: text(row, "connection"),
      mqtt_session: text(row, "mqtt_session"),
      night_light: flag(row, "night_light"),
      day_night: flag(row, "day_night"),
      headphones: flag(row, "headphones"),
    })),
    request_id: text(value, "request_id"),
  };
}

function yesNo(value: boolean): string {
  return value ? "yes" : "no";
}

export function formatSupportSummary(summary: SupportSummary): string {
  const modules =
    summary.modules.length > 0
      ? summary.modules.map((item) => `${item.module} ${item.version}`).join(", ")
      : "none";
  const schemas =
    summary.schemas.length > 0
      ? summary.schemas.map((item) => `${item.store}=v${item.version}`).join(", ")
      : "none";
  const helpers = [
    `7-Zip=${yesNo(summary.helpers.seven_zip)}`,
    `FFmpeg=${yesNo(summary.helpers.ffmpeg)}`,
    `studio_media=${yesNo(summary.helpers.studio_media)}`,
    `review_encoder=${yesNo(summary.helpers.review_encoder)}`,
  ].join(", ");

  const lines = [
    `Kit & Bard ${summary.version} (${summary.edition}, ${summary.license})`,
    `Modules: ${modules}`,
    `Platform: ${summary.platform} · ${summary.go_version}`,
    `Access: auth_mode=${summary.auth_mode}, https=${yesNo(summary.https)}`,
    `Status: ready=${yesNo(summary.ready)}, health=${summary.health_state}, storage=${summary.storage} (${summary.storage_layout})`,
    `Schemas: ${schemas}`,
    `Accounts: players=${summary.account}, studio=${summary.studio_account}`,
    `Helpers: ${helpers}`,
  ];

  if (summary.dependencies.length > 0) {
    const deps = summary.dependencies.map((d) => `${d.kind}=${d.status}`).join(", ");
    lines.push(`Dependencies: ${deps}`);
  }

  if (summary.players.length > 0) {
    lines.push(`Players (${summary.players.length}):`);
    for (const p of summary.players) {
      const model = p.model || "unknown";
      const fw = p.firmware || "unknown";
      const caps = [
        `night_light=${yesNo(p.night_light)}`,
        `day_night=${yesNo(p.day_night)}`,
        `headphones=${yesNo(p.headphones)}`,
      ].join(", ");
      lines.push(`  - ${model} (fw ${fw}): ${p.connection}, mqtt=${p.mqtt_session}, ${caps}`);
    }
  }

  if (summary.request_id) {
    lines.push(`Request ID: ${summary.request_id}`);
  }
  return lines.join("\n");
}
