// Routines, Activity/Stats & Herald/Jukebox routes for demo.kitandbard.com.
import { heraldCoverURL } from "./art";
import { errorResponse, jsonResponse, readJSONBody } from "./http";
import { handleSettingsRoutes } from "./routes-settings";
import type { DemoState } from "./state";

const DEMO_PLAYED = [
  {
    card_id: "demoPine",
    title: "The Whispering Pine",
    milliseconds: 84 * 60_000,
    days: 5,
    finishes: 2,
    reached: 4,
    chapters: 4,
    first_play: false,
    weeks_running: 3,
    hidden: false,
  },
  {
    card_id: "demoStars",
    title: "Starlight Lullabies",
    milliseconds: 52 * 60_000,
    days: 4,
    finishes: 1,
    reached: 3,
    chapters: 3,
    first_play: false,
    weeks_running: 2,
    hidden: false,
  },
  {
    card_id: "demoTrain",
    title: "Grandpa's Train Stories",
    milliseconds: 38 * 60_000,
    days: 3,
    finishes: 0,
    reached: 2,
    chapters: 3,
    first_play: true,
    weeks_running: 1,
    hidden: false,
  },
];

const DEMO_HOURS = [
  0, 0, 0, 0, 0, 0, 0, 18, 12, 4, 0, 0, 8, 14, 10, 6, 12, 16, 22, 48, 28, 6, 0, 0,
].map((m) => m * 60_000);

function isoDay(ms: number): string {
  return new Date(ms).toISOString().slice(0, 10);
}

function buildListeningReport(state: DemoState) {
  const today = isoDay(state.now);
  const days = Array.from({ length: 7 }, (_, i) => ({
    day: isoDay(state.now - (6 - i) * 86_400_000),
    milliseconds: (24 + ((i * 11) % 35)) * 60_000,
    cards: 2 + (i % 3),
    card_id: "demoPine",
  }));
  const totalMs = days.reduce((s, d) => s + d.milliseconds, 0);
  const firstDay = days[0]?.day ?? today;
  return {
    timezone: state.timezone,
    today,
    first: firstDay,
    last: today,
    running: true,
    tracked_from: isoDay(state.now - 30 * 86_400_000),
    milliseconds: totalMs,
    days_counted: 7,
    days_listened: 7,
    average_ms: Math.round(totalMs / 7),
    days_in_a_row: 7,
    row_running: true,
    chapters: 22,
    cards: 6,
    sessions: 14,
    finished: 3,
    first_plays: true,
    rows_covered: true,
    days,
    top_day: days[days.length - 1] ?? null,
    top_week: {
      first: firstDay,
      last: today,
      milliseconds: totalMs,
      cards: 6,
      sessions: 14,
      finished: 3,
    },
    top_month: null,
    previous: null,
    played: DEMO_PLAYED,
    hours: DEMO_HOURS,
    players: state.players.map((p, idx) => ({
      player_id: p.id,
      name: p.name,
      milliseconds: (95 - idx * 25) * 60_000,
      card_id: idx === 0 ? "demoPine" : "demoStars",
    })),
    repeats: [{ card_id: "demoPine", key: "02", title: "Lantern Hollow", plays: 6 }],
    calendar: days,
  };
}

function applyHeraldCommand(
  state: DemoState,
  playerId: string,
  body: Record<string, unknown>,
): Response {
  const p = state.players.find((pl) => pl.id === playerId);
  if (!p || p.connection !== "online") return errorResponse("player_unavailable", 409);
  const action = String(body["action"] ?? "");
  if (action === "play" && typeof body["card_id"] === "string") {
    const ch = typeof body["chapter_key"] === "string" ? body["chapter_key"] : undefined;
    state.startCardOnPlayer(p, body["card_id"], ch);
  } else if (action === "pause" || action === "resume") {
    p.playback = action === "pause" ? "paused" : "playing";
    state.broadcastPlayers();
  } else if (action === "volume" && typeof body["level"] === "number") {
    p.volume_step = Math.max(0, Math.min(p.volume_max ?? 16, Math.round(body["level"])));
    p.volume = Math.ceil((p.volume_step * 100) / 16);
    state.broadcastPlayers();
  }
  return jsonResponse({ status: "sent" });
}

function handleHeraldRoutes(
  state: DemoState,
  path: string,
  method: string,
  body: Record<string, unknown>,
): Response | null {
  if (path === "/api/herald/v1/jukebox" && method === "GET") {
    return jsonResponse({
      name: "Living Room Jukebox",
      controls: ["play", "pause", "volume", "chapters"],
      open: true,
      closed: "",
      status: "ready",
      theme: "system",
      players: state.heraldPlayers(),
      people: state.listeners.map((l) => ({
        id: l.id,
        name: l.name,
        colour: l.colour,
        players: l.players,
      })),
      cards: state.heraldCards(),
      revision: 1,
    });
  }
  if (path === "/api/herald/v1/jukebox/popular" && method === "GET") {
    return jsonResponse({
      cards: ["demoPine", "demoStars", "demoTrain"],
      recent: ["demoPine", "demoJazz", "demoMorning"],
    });
  }
  const cardMatch = /^\/api\/herald\/v1\/cards\/([^/]+)$/.exec(path);
  if (cardMatch?.[1] && method === "GET") {
    const seed = state.cards.find((c) => c.card.id === decodeURIComponent(cardMatch[1] ?? ""));
    if (!seed) return errorResponse("card_not_found", 404);
    return jsonResponse({
      id: seed.card.id,
      title: seed.card.title,
      cover: heraldCoverURL(seed.card.id),
      chapters: seed.chapters.map((ch) => ({
        key: ch.key,
        title: ch.title,
        label: ch.label ?? ch.key,
        icon: `${heraldCoverURL(seed.card.id)}-icon`,
      })),
    });
  }
  const cmdMatch = /^\/api\/herald\/v1\/players\/([^/]+)\/commands$/.exec(path);
  if (cmdMatch?.[1] && method === "POST") {
    return applyHeraldCommand(state, decodeURIComponent(cmdMatch[1]), body);
  }
  return null;
}

async function runDemoRoutine(
  state: DemoState,
  routineId: number,
  init?: RequestInit,
): Promise<Response> {
  const routine = state.routines.find((r) => r.id === routineId);
  if (!routine) return errorResponse("routine_not_found", 404);
  const body = await readJSONBody(init);
  const playerId = String(body["player_id"] ?? routine.players[0] ?? "demo-reading-nook");
  const lastType = routine.steps[routine.steps.length - 1]?.type;
  const run = {
    id: ++state.nextId,
    routine_id: routine.id,
    name: routine.name,
    player_id: playerId,
    scheduled: false,
    status: "done",
    step: routine.steps.length,
    step_count: routine.steps.length,
    ...(lastType ? { step_type: lastType } : {}),
    notes: [],
    started_at: Date.now(),
    ended_at: Date.now(),
  };
  state.routineRuns.unshift(run);
  const playStep = routine.steps.find((s) => s.type === "play" && s.card_id);
  const target = state.players.find((p) => p.id === playerId);
  if (playStep?.card_id && target)
    state.startCardOnPlayer(target, playStep.card_id, playStep.chapter_key);
  state.broadcastRoutine(run);
  return jsonResponse({ run_id: run.id });
}

async function handleRoutines(
  state: DemoState,
  url: URL,
  method: string,
  init?: RequestInit,
): Promise<Response | null> {
  const path = url.pathname;
  if (path === "/api/v1/routines" && method === "GET") {
    return jsonResponse({
      routines: state.routines,
      max_routines: 50,
      max_steps: 20,
      max_times: 8,
    });
  }
  if (path === "/api/v1/routines/runs" && method === "GET")
    return jsonResponse({ runs: state.routineRuns });
  if (path === "/api/v1/routines/today" && method === "GET") {
    const playerId = url.searchParams.get("player") ?? "";
    const planned = state.routines
      .filter((r) => r.enabled && (!playerId || r.players.includes(playerId)))
      .map((r) => ({
        routine_id: r.id,
        name: r.name,
        slot: r.times[0] ?? "19:30",
        start_at: state.now + 7_200_000,
        status: "upcoming",
      }));
    return jsonResponse({ timezone: state.timezone, player_id: playerId, planned });
  }
  const runMatch = /^\/api\/v1\/routines\/(\d+)\/run$/.exec(path);
  if (runMatch?.[1] && method === "POST") return runDemoRoutine(state, Number(runMatch[1]), init);
  return null;
}

function handleHistoryAndStats(state: DemoState, path: string, method: string): Response | null {
  if (path === "/api/v1/history" && method === "GET")
    return jsonResponse({ entries: state.history, next: "" });
  if (path === "/api/v1/history/summary" && method === "GET") {
    const ms = state.history.reduce((s, e) => s + Math.max(0, e.ended_at - e.started_at), 0);
    return jsonResponse({
      milliseconds: ms,
      days: [
        { date: isoDay(state.now), milliseconds: Math.round(ms * 0.4) },
        { date: isoDay(state.now - 86_400_000), milliseconds: Math.round(ms * 0.6) },
      ],
      cards: [
        {
          card_id: "demoPine",
          card_title: "The Whispering Pine",
          inspectable: true,
          milliseconds: 52 * 60_000,
        },
      ],
      sources: [
        { source: "physical", sessions: 4, milliseconds: Math.round(ms * 0.7) },
        { source: "remote", sessions: 1, milliseconds: Math.round(ms * 0.2) },
        { source: "routine", sessions: 1, milliseconds: Math.round(ms * 0.1) },
      ],
      play_sends: [],
    });
  }
  if (path === "/api/v1/history/sessions" && method === "GET") {
    const sessions = state.history.map((e) => ({
      day: isoDay(e.started_at),
      session: {
        id: `sess-${e.id}`,
        source: e.source ?? "physical",
        started_at: e.started_at,
        ended_at: e.ended_at,
        entries: [e],
      },
    }));
    return jsonResponse({ timezone: state.timezone, sessions });
  }
  if (path === "/api/v1/history/retention")
    return jsonResponse({ days: 365, source: "default", fallback_days: 365 });
  if (path === "/api/v1/history/listeners" && method === "GET")
    return jsonResponse({ entries: [] });
  if (path === "/api/v1/history/listeners/sessions" && method === "GET") {
    return jsonResponse({
      range: "today",
      timezone: state.timezone,
      today: isoDay(state.now),
      yesterday: isoDay(state.now - 86_400_000),
      sessions: [],
      entries: [],
    });
  }
  if (path === "/api/v1/listening/report" && method === "GET")
    return jsonResponse(buildListeningReport(state));
  if (path === "/api/v1/listening/settings") {
    return jsonResponse({
      settings: { totals_days: 1095, week: [], month: [], year: [] },
      history_days: 365,
      default_days: 1095,
    });
  }
  return null;
}

export async function handleExtraRoutes(
  state: DemoState,
  url: URL,
  method: string,
  init?: RequestInit,
): Promise<Response | null> {
  if (url.pathname.startsWith("/api/herald/v1")) {
    return handleHeraldRoutes(
      state,
      url.pathname,
      method,
      method === "GET" ? {} : await readJSONBody(init),
    );
  }
  return (
    (await handleRoutines(state, url, method, init)) ??
    handleHistoryAndStats(state, url.pathname, method) ??
    (await handleSettingsRoutes(state, url.pathname, method, init))
  );
}
