// Players, hardware settings, shortcuts, commands and battery route handlers for demo.kitandbard.com.
import type { HardwareAlarmDraft, HardwareView, PlayerView } from "../api/types.gen";
import { createDemoBatterySamples } from "./fixtures";
import { errorResponse, jsonResponse, noContent, readJSONBody } from "./http";
import type { DemoState } from "./state";

function clearPlayback(player: PlayerView): void {
  player.playback = "stopped";
  player.active_card_id = "";
  player.card_title = "";
  player.chapter_title = "";
  player.track_title = "";
  player.cover_url = "";
  player.icon_url = "";
  player.position = null;
  player.duration = null;
  player.stream = false;
}

function applyVolumeOrSleep(
  player: PlayerView,
  action: string,
  body: Record<string, unknown>,
  now: number,
): boolean {
  if (action === "volume_up" || action === "volume_down" || action === "volume") {
    const max = player.volume_max ?? 16;
    const cur = player.volume_step ?? 6;
    const req =
      typeof body["level"] === "number"
        ? body["level"]
        : action === "volume_up"
          ? cur + 1
          : cur - 1;
    player.volume_step = Math.max(0, Math.min(max, Math.round(req)));
    player.volume = Math.ceil((player.volume_step * 100) / 16);
    return true;
  }
  if (action === "sleep") {
    const secs =
      typeof body["seconds"] === "number" ? Math.max(0, Math.round(body["seconds"])) : 900;
    player.sleep_timer_active = secs > 0;
    player.sleep_timer_seconds = secs > 0 ? secs : null;
    player.sleep_timer_observed_at = now;
    return true;
  }
  if (action === "sleep_cancel") {
    player.sleep_timer_active = false;
    player.sleep_timer_seconds = null;
    player.sleep_timer_observed_at = now;
    return true;
  }
  return false;
}

function applyStartAction(state: DemoState, player: PlayerView, raw: unknown): Response {
  const start = raw as Record<string, unknown>;
  const sec = typeof start["seconds_in"] === "number" ? start["seconds_in"] : 0;
  state.startCardOnPlayer(
    player,
    String(start["card_id"] ?? ""),
    String(start["chapter_key"] ?? ""),
    sec,
  );
  return jsonResponse({ status: "sent" });
}

function applyCommand(
  state: DemoState,
  player: PlayerView,
  body: Record<string, unknown>,
): Response {
  const action = String(body["action"] ?? "");
  const now = Date.now();
  if (player.connection !== "online") return errorResponse("player_unavailable", 409);
  if (action === "start" && typeof body["start"] === "object" && body["start"] !== null) {
    return applyStartAction(state, player, body["start"]);
  }
  if (action === "light") {
    if (!player.can_control_light) return errorResponse("unsupported_model", 400);
  } else if (action === "pause" || action === "resume") {
    player.playback = action === "pause" ? "paused" : "playing";
  } else if (action === "stop") {
    clearPlayback(player);
  } else if (!applyVolumeOrSleep(player, action, body, now) && action !== "refresh") {
    return errorResponse("unsupported_action", 400);
  }
  player.observed_at = now;
  player.last_update_at = now;
  player.control_revision = state.nextControlRev();
  state.recordCommand(player, action);
  state.broadcastPlayers();
  return jsonResponse({ status: "sent" });
}

function applyNavigate(
  state: DemoState,
  player: PlayerView,
  body: Record<string, unknown>,
): Response {
  const seed = state.cards.find((c) => c.card.id === player.active_card_id);
  if (!seed || player.connection !== "online") return errorResponse("player_unavailable", 409);
  const action = String(body["action"] ?? "");
  const idx = Math.max(
    0,
    seed.chapters.findIndex((c) => c.key === player.active_chapter_key),
  );
  if (action === "seek" && typeof body["seconds"] === "number") {
    player.position = Math.max(0, Math.min(player.duration ?? 300, Math.round(body["seconds"])));
  } else {
    const nextIdx =
      action === "next" ? Math.min(seed.chapters.length - 1, idx + 1) : Math.max(0, idx - 1);
    const ch = seed.chapters[nextIdx];
    if (ch) {
      player.active_chapter_key = ch.key;
      player.active_track_key = ch.tracks[0]?.key ?? ch.key;
      player.chapter_title = ch.title;
      player.track_title = ch.tracks[0]?.title ?? ch.title;
      player.chapter_number = nextIdx + 1;
      player.chapter_label = ch.label ?? String(nextIdx + 1);
      player.duration = ch.duration;
      player.position = 0;
    }
  }
  player.position_observed_at = Date.now();
  player.control_revision = state.nextControlRev();
  state.recordCommand(player, action, { chapter_key: player.active_chapter_key });
  state.broadcastPlayers();
  return jsonResponse({
    status: "sent",
    card_id: player.active_card_id,
    chapter_key: player.active_chapter_key,
    track_key: player.active_track_key,
    seconds: player.position,
  });
}

function applyHardwareLimits(
  state: DemoState,
  hw: HardwareView,
  playerId: string,
  body: Record<string, unknown>,
): void {
  if (typeof body["day_max"] === "number") hw.day_max = body["day_max"];
  if (typeof body["night_max"] === "number") hw.night_max = body["night_max"];
  if (typeof body["day_starts"] === "string") hw.day_starts = body["day_starts"];
  if (typeof body["night_starts"] === "string") hw.night_starts = body["night_starts"];
  const p = state.players.find((pl) => pl.id === playerId);
  if (!p) return;
  p.day_night = {
    day_max: hw.day_max,
    night_max: hw.night_max,
    day_starts: hw.day_starts,
    night_starts: hw.night_starts,
  };
  p.volume_max = p.day_mode === false ? hw.night_max : hw.day_max;
  state.broadcastPlayers();
}

function updateHardware(
  state: DemoState,
  playerId: string,
  body: Record<string, unknown>,
): Response {
  const hw = state.hardware.get(playerId);
  if (!hw) return errorResponse("player_not_found", 404);
  const action = String(body["action"] ?? "");
  if (action === "limits") {
    applyHardwareLimits(state, hw, playerId, body);
  } else if (action === "alarm_add" && body["alarm"]) {
    hw.alarms.push({
      index: hw.alarms.length,
      editable: true,
      copyable: true,
      setting: body["alarm"] as HardwareAlarmDraft,
    });
  } else if (action === "alarm_update" && typeof body["index"] === "number" && body["alarm"]) {
    const slot = hw.alarms.find((a) => a.index === body["index"]);
    if (slot) slot.setting = body["alarm"] as HardwareAlarmDraft;
  } else if (action === "alarm_delete" && typeof body["index"] === "number") {
    hw.alarms = hw.alarms.filter((a) => a.index !== body["index"]);
  }
  hw.read_at = Date.now();
  hw.revision = `hw-rev-${++state.revCounter}`;
  return jsonResponse(hw);
}

function handlePreferences(
  state: DemoState,
  method: string,
  body: Record<string, unknown>,
): Response {
  if (method === "GET")
    return jsonResponse({ revision: state.prefRevision, players: state.preferences });
  const incoming = Array.isArray(body["players"]) ? body["players"] : [];
  const byId = new Map(state.preferences.map((p) => [p.id, p]));
  const next = incoming
    .map((raw) => {
      const row = raw as Record<string, unknown>;
      const existing = byId.get(String(row["id"] ?? ""));
      if (!existing) return null;
      return {
        ...existing,
        alias: typeof row["alias"] === "string" ? row["alias"] : existing.alias,
        hidden: typeof row["hidden"] === "boolean" ? row["hidden"] : existing.hidden,
        shell_colour:
          typeof row["shell_colour"] === "string"
            ? row["shell_colour"] || "white"
            : existing.shell_colour,
        history_paused:
          typeof row["history_paused"] === "boolean"
            ? row["history_paused"]
            : existing.history_paused,
      };
    })
    .filter((entry): entry is NonNullable<typeof entry> => entry !== null);
  if (next.length > 0) state.preferences = next;
  state.prefRevision += 1;
  state.broadcastPlayers();
  return jsonResponse({ revision: state.prefRevision, players: state.preferences });
}

async function handlePauseAll(state: DemoState, init?: RequestInit): Promise<Response> {
  const body = await readJSONBody(init);
  const targets = Array.isArray(body["players"]) ? body["players"] : [];
  const results = targets.map((t) => {
    const id = String((t as Record<string, unknown>)["id"] ?? "");
    const p = state.players.find((pl) => pl.id === id);
    if (!p || p.connection !== "online" || p.playback !== "playing")
      return { id, status: "skipped" };
    p.playback = "paused";
    p.control_revision = state.nextControlRev();
    state.recordCommand(p, "pause");
    return { id, status: "sent" };
  });
  state.broadcastPlayers();
  return jsonResponse({ players: results });
}

async function handleBatterySettings(
  state: DemoState,
  method: string,
  init?: RequestInit,
): Promise<Response> {
  if (method === "PUT") {
    const body = await readJSONBody(init);
    const cfg = (body["config"] ?? body) as Record<string, unknown>;
    state.batteryConfig = {
      revision: state.batteryConfig.revision + 1,
      enabled: typeof cfg["enabled"] === "boolean" ? cfg["enabled"] : state.batteryConfig.enabled,
      retention_days:
        typeof cfg["retention_days"] === "number"
          ? cfg["retention_days"]
          : state.batteryConfig.retention_days,
      card_context:
        typeof cfg["card_context"] === "boolean"
          ? cfg["card_context"]
          : state.batteryConfig.card_context,
    };
  }
  return jsonResponse(state.batteryConfig);
}

async function handleCollectionRoutes(
  state: DemoState,
  path: string,
  method: string,
  init?: RequestInit,
): Promise<Response | null> {
  if (path === "/api/v1/players" && method === "GET") return jsonResponse(state.playerList());
  if (path === "/api/v1/players/preferences") {
    return handlePreferences(state, method, method === "GET" ? {} : await readJSONBody(init));
  }
  if (path === "/api/v1/players/pause-all" && method === "POST") return handlePauseAll(state, init);
  if (path === "/api/v1/battery/settings") return handleBatterySettings(state, method, init);
  if (path === "/api/v1/commands" && method === "GET")
    return jsonResponse({ entries: state.commands, before: 0 });
  return null;
}

function handleSinglePlayerGets(state: DemoState, playerId: string, tail: string): Response | null {
  if (tail === "hardware") return jsonResponse(state.hardware.get(playerId));
  if (tail === "shortcuts") {
    const pinned = state.cards
      .filter((c) => c.annotation.pinned && c.annotation.visibility === "library")
      .map((c) => ({
        id: c.card.id,
        title: c.card.title,
        cover_url: c.card.cover_url,
        observed_at: c.card.played_at ?? state.now,
      }));
    const recent = state.cards
      .filter(
        (c) => !c.quarantined && c.annotation.visibility === "library" && c.card.played_at !== null,
      )
      .slice(0, 6)
      .map((c) => ({
        id: c.card.id,
        title: c.card.title,
        cover_url: c.card.cover_url,
        observed_at: c.card.played_at ?? state.now,
      }));
    return jsonResponse({ player_id: playerId, pinned, recent });
  }
  if (tail === "battery") {
    const now = Date.now();
    const samples = createDemoBatterySamples(playerId, now);
    return jsonResponse({
      config: state.batteryConfig,
      samples,
      summary: {
        samples: samples.length,
        battery_readings: samples.length,
        charging_readings: samples.length,
        paired_observation_ms: 129_600_000,
        uncovered_ms: 0,
        gaps: 0,
      },
      from: now - 36 * 3_600_000,
      to: now,
    });
  }
  if (tail === "battery/forecast") {
    return jsonResponse({
      state: "learning",
      forecast: null,
      record: { checks: [], tolerance: 10, validated: false },
    });
  }
  return null;
}

async function handleSinglePlayerMutations(
  state: DemoState,
  player: PlayerView,
  tail: string,
  method: string,
  init?: RequestInit,
): Promise<Response | null> {
  if (tail === "commands" && method === "POST")
    return applyCommand(state, player, await readJSONBody(init));
  if (tail === "navigate" && method === "POST")
    return applyNavigate(state, player, await readJSONBody(init));
  if (tail === "hardware" && method === "PUT")
    return updateHardware(state, player.id, await readJSONBody(init));
  const shortcutPlay = /^shortcuts\/([^/]+)\/play$/.exec(tail);
  if (shortcutPlay?.[1] && method === "POST") {
    state.startCardOnPlayer(player, decodeURIComponent(shortcutPlay[1]));
    return jsonResponse({ status: "sent" });
  }
  return tail.startsWith("hardware/") ? noContent() : null;
}

export async function handlePlayerRoutes(
  state: DemoState,
  path: string,
  method: string,
  init?: RequestInit,
): Promise<Response | null> {
  const col = await handleCollectionRoutes(state, path, method, init);
  if (col) return col;
  const m = /^\/api\/v1\/players\/([^/]+)\/(.+)$/.exec(path);
  if (!m?.[1] || m[2] === undefined) return null;
  const playerId = decodeURIComponent(m[1]);
  const player = state.players.find((p) => p.id === playerId);
  if (!player) return errorResponse("player_not_found", 404);
  if (method === "GET") {
    const hit = handleSinglePlayerGets(state, playerId, m[2]);
    if (hit) return hit;
  }
  return handleSinglePlayerMutations(state, player, m[2], method, init);
}
