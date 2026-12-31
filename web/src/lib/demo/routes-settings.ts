// Setup, Account, System, Settings, Keys & Privacy routes for demo.kitandbard.com.
import { jsonResponse, noContent, readJSONBody } from "./http";
import type { DemoState } from "./state";

function diagnosticsPayload(now: number): unknown {
  return {
    config: {
      enabled: true,
      interval_minutes: 15,
      resolvers: ["1.1.1.1"],
      notices: false,
      quiet_start: 1260,
      quiet_end: 420,
      away: "",
    },
    results: [
      {
        kind: "api",
        host: "demo-synthetic",
        status: "ok",
        checked_at: now,
        last_success_at: now,
        latency_ms: 12,
      },
    ],
    running: false,
    next_check_at: now + 900_000,
    manual_after: 0,
    notice: "",
    notice_at: 0,
    address: "demo.kitandbard.com",
    address_changed_at: 0,
  };
}

function notificationsPayload(): unknown {
  return {
    settings: {
      quiet_start: 1260,
      quiet_end: 420,
      battery: { enabled: true, threshold: 20, evening: 1170, morning: 450, levels: [20, 10] },
    },
    channels: [],
    events: ["battery_low", "bedtime_charge"],
    push_key: "",
  };
}

function systemPayloads(state: DemoState): Record<string, unknown> {
  const now = Date.now();
  return {
    "/api/v1/auth/me": { id: 0, name: "", role: "admin" },
    "/api/v1/setup/status": {
      modules: ["players"],
      auth_mode: "none",
      needs_claim: false,
      yoto_configured: true,
      studio_configured: false,
      callback_url: "https://demo.kitandbard.com/yoto/callback",
      https: true,
      paste_callback: false,
    },
    "/api/v1/yoto/account": { status: "ok", studio: "not_required" },
    "/api/v1/system/status": {
      ready: true,
      storage: "ok",
      web: "embedded",
      authentication: "none",
      account: "ok",
      studio_account: "not_required",
      needs_admin: false,
    },
    "/api/v1/system/health": {
      verdict: {
        state: "ok",
        cause: "",
        detail: "",
        grant: "",
        since: state.now - 86_400_000,
        checked_at: now,
      },
      resolvers: ["1.1.1.1"],
      away: "",
    },
    "/api/v1/system/diagnostics": diagnosticsPayload(now),
    "/api/v1/system/checkin": {
      enabled: false,
      endpoint_configured: false,
      last_sent_at: 0,
      last_status: "",
      last_payload_json: "",
      preview_json: JSON.stringify(
        {
          install_id: "(random UUID generated if you opt in)",
          version: "0.1.0",
          modules: { players: "0.1.0", studio: "0.1.0" },
          arch: "amd64",
          origin_mode: "https",
        },
        null,
        2,
      ),
      worker_url: "https://github.com/clevermischief/kit-and-bard-checkin",
    },
    "/api/v1/notifications": notificationsPayload(),
    "/api/v1/services": { services: [], max: 10 },
    "/api/v1/instance/export": { format_version: 1, enabled_modules: ["players"], sections: [] },
    "/api/v1/backup": {
      studio_media: false,
      encryption: false,
      default_name: "demo-backup.zip",
      min_password: 8,
      max_password: 128,
    },
  };
}

function demoKeysPayload(state: DemoState): unknown {
  return {
    keys: [
      {
        id: 1,
        name: "Living Room Tablet Jukebox",
        all_players: true,
        players: [],
        all_cards: true,
        cards: [],
        preset: "jukebox",
        permissions: ["players:read", "players:control", "library:read"],
        schedule: [],
        paused: false,
        origins: [],
        people: "all",
        people_ids: [],
        theme: "system",
        expires_at: 0,
        created_at: state.now - 10 * 86_400_000,
        last_used_at: state.now - 1_800_000,
        last_used_ip: "demo",
        revision: 1,
        secret: "demo",
      },
    ],
    permissions: ["players:read", "players:control", "library:read"],
    presets: [{ id: "jukebox", permissions: ["players:read", "players:control", "library:read"] }],
    max_keys: 20,
    max_players: 20,
    max_cards: 500,
    max_origins: 10,
    max_windows: 14,
    max_name_length: 80,
    max_people: 8,
  };
}

function demoSummaryPayload(state: DemoState): unknown {
  return {
    modules: ["players"],
    history_retention_days: 365,
    battery_retention_days: 365,
    battery_enabled: true,
    studio_media_enabled: false,
    items: [
      {
        kind: "players",
        count: state.players.length,
        oldest_at: state.now - 30 * 86_400_000,
        bytes: 4096,
        retention_days: 0,
      },
      {
        kind: "library",
        count: state.cards.length,
        oldest_at: state.now - 60 * 86_400_000,
        bytes: 32_768,
        retention_days: 0,
      },
      {
        kind: "history",
        count: state.history.length,
        oldest_at: state.now - 3 * 86_400_000,
        bytes: 8192,
        retention_days: 365,
      },
    ],
    players: state.players.map((p) => ({
      id: p.id,
      name: p.name,
      model: p.model,
      history_count: 2,
      battery_count: 13,
      bookmark_count: 1,
      snapshot_count: 3,
    })),
  };
}

function demoSupportPayload(): unknown {
  return {
    version: "0.1.0-demo",
    edition: "community",
    license: "AGPL-3.0-only",
    source_url: "https://github.com/clevermischief/kit-and-bard",
    modules: [{ module: "players", version: "0.1.0" }],
    platform: "browser-demo",
    go_version: "none",
    auth_mode: "none",
    https: true,
    ready: true,
    storage: "memory",
    storage_layout: "demo",
    schemas: [],
    account: "ok",
    studio_account: "not_required",
    health_state: "ok",
    dependencies: [],
    helpers: { seven_zip: false, ffmpeg: false, studio_media: false, review_encoder: false },
    players: [],
    request_id: "demo",
  };
}

export async function handleSettingsRoutes(
  state: DemoState,
  path: string,
  method: string,
  init?: RequestInit,
): Promise<Response | null> {
  if (path === "/api/v1/settings/timezone") {
    if (method === "PUT") {
      const body = await readJSONBody(init);
      if (typeof body["timezone"] === "string") state.timezone = body["timezone"];
    }
    return jsonResponse({ timezone: state.timezone, server: "UTC", server_set: true });
  }
  if (method === "GET") {
    const simple = systemPayloads(state)[path];
    if (simple !== undefined) return jsonResponse(simple);
    if (path === "/api/v1/keys") return jsonResponse(demoKeysPayload(state));
    if (path === "/api/v1/data/summary") return jsonResponse(demoSummaryPayload(state));
    if (path === "/api/v1/system/support") return jsonResponse(demoSupportPayload());
  }
  if (method === "DELETE") return noContent();
  return null;
}
