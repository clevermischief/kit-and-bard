// Library, card details, annotations, bookmarks, listeners and embargo routes for demo.kitandbard.com.
import type { ContentTitle, RelatedCard } from "../api/types.gen";
import { buildCardDetail, type DemoCardSeed } from "./fixtures";
import { errorResponse, jsonResponse, noContent, readJSONBody } from "./http";
import type { DemoState } from "./state";

function buildLibraryPayload(state: DemoState) {
  const visible = state.cards.filter((c) => !(state.quarantineEnabled && c.quarantined));
  const quarantined = state.quarantineEnabled
    ? state.cards
        .filter((c) => c.quarantined)
        .map((c) => ({
          gift: { id: c.card.id, first_seen: c.card.added_at ?? state.now },
          added_at: c.card.added_at,
          reveal_at: state.now + 14 * 86_400_000,
          reveal_date: "2027-01-05",
        }))
    : [];
  return {
    status: "ready",
    cards: visible.map((c) => c.card),
    synced_at: state.now - 300_000,
    quarantine_enabled: state.quarantineEnabled,
    quarantined,
    additions: [{ at: state.now - 2 * 86_400_000, count: 1, first_seen: false }],
    embargo_policy: { scope: "all", release: "play", days: 14 },
  };
}

function buildRelationships(state: DemoState, cardId: string) {
  const seed = state.cards.find((c) => c.card.id === cardId);
  const seriesName = seed?.card.series ?? "";
  const seriesPeers: RelatedCard[] = seriesName
    ? state.cards
        .filter((c) => c.card.series === seriesName && !c.quarantined)
        .map((c) => ({
          id: c.card.id,
          title: c.card.title,
          kind: c.card.kind,
          archived: c.annotation.visibility === "archived",
          position: c.card.shelf_position ?? null,
        }))
    : [];
  const idx = seriesPeers.findIndex((p) => p.id === cardId);
  return {
    card_id: cardId,
    revision: 1,
    setting: {
      mode: seriesName ? "reported" : "none",
      title: seriesName,
      position: seed?.card.shelf_position ?? null,
    },
    series_title: seriesName,
    position: seed?.card.shelf_position ?? null,
    versions: [],
    suggestions: [],
    series: seriesPeers,
    previous: idx > 0 ? [seriesPeers[idx - 1]] : [],
    next: idx >= 0 && idx + 1 < seriesPeers.length ? [seriesPeers[idx + 1]] : [],
  };
}

async function handleCardAnnotation(
  seed: DemoCardSeed,
  method: string,
  init?: RequestInit,
): Promise<Response> {
  if (method === "PUT") {
    const body = await readJSONBody(init);
    if (typeof body["pinned"] === "boolean") seed.annotation.pinned = body["pinned"];
    if (typeof body["notes"] === "string") seed.annotation.notes = body["notes"];
    if (body["visibility"] === "library" || body["visibility"] === "archived") {
      seed.annotation.visibility = body["visibility"];
    }
    seed.annotation.revision += 1;
  }
  return jsonResponse(seed.annotation);
}

async function handleCardPlay(
  state: DemoState,
  cardId: string,
  init?: RequestInit,
): Promise<Response> {
  const body = await readJSONBody(init);
  const player = state.players.find((p) => p.id === String(body["player_id"] ?? ""));
  if (!player) return errorResponse("player_not_found", 404);
  const ch = typeof body["chapter_key"] === "string" ? body["chapter_key"] : undefined;
  const startAt = body["start_over"] === true ? 0 : undefined;
  const ok = state.startCardOnPlayer(player, cardId, ch, startAt);
  return ok ? jsonResponse({ status: "sent" }) : errorResponse("player_unavailable", 409);
}

async function handleCardBookmark(
  state: DemoState,
  cardId: string,
  method: string,
  init?: RequestInit,
): Promise<Response> {
  const cur = state.bookmarks.get(cardId) ?? {
    card_id: cardId,
    enabled: false,
    revision: 1,
    points: [],
  };
  if (method === "PUT") {
    const body = await readJSONBody(init);
    if (typeof body["enabled"] === "boolean") cur.enabled = body["enabled"];
    cur.revision += 1;
    state.bookmarks.set(cardId, cur);
  }
  return jsonResponse(cur);
}

async function handleCardListeners(seed: DemoCardSeed, init?: RequestInit): Promise<Response> {
  const body = await readJSONBody(init);
  if (Array.isArray(body["listeners"])) seed.listenerCard.listeners = body["listeners"].map(Number);
  if (typeof body["stars"] === "number") seed.listenerCard.stars = body["stars"];
  seed.listenerCard.revision += 1;
  return jsonResponse(seed.listenerCard);
}

function handleCardStreamTail(state: DemoState, tail: string): Response | null {
  if (tail === "stream-limit") return jsonResponse({ minutes: 0 });
  if (tail.startsWith("streams/")) {
    return jsonResponse({
      status: "ok",
      reason: "",
      format: "mp3",
      http_status: 200,
      icy: true,
      playlist: false,
      head_failed: false,
      home_network: false,
      checked_at: Date.now(),
      played_at: state.now - 3_600_000,
    });
  }
  return null;
}

async function handleCardRoute(
  state: DemoState,
  path: string,
  method: string,
  init?: RequestInit,
): Promise<Response | null> {
  const m = /^\/api\/v1\/cards\/([^/]+)(?:\/(.+))?$/.exec(path);
  if (!m?.[1]) return null;
  const cardId = decodeURIComponent(m[1]);
  const tail = m[2] ?? "";
  const seed = state.cards.find((c) => c.card.id === cardId);
  if (!seed) return errorResponse("card_not_found", 404);

  if (tail === "" && method === "GET") return jsonResponse(buildCardDetail(seed));
  if (tail === "annotation") return handleCardAnnotation(seed, method, init);
  if (tail === "listeners" && method === "PUT") return handleCardListeners(seed, init);
  if (tail === "relationships") return jsonResponse(buildRelationships(state, cardId));
  if (tail === "bookmark") return handleCardBookmark(state, cardId, method, init);
  if ((tail === "play" || tail === "bookmark/play") && method === "POST") {
    return handleCardPlay(state, cardId, init);
  }
  return handleCardStreamTail(state, tail);
}

function handleLibraryGets(state: DemoState, path: string): Response | null {
  if (path === "/api/v1/library") return jsonResponse(buildLibraryPayload(state));
  if (path === "/api/v1/artwork/status") {
    return jsonResponse({
      registered: state.cards.length * 2,
      ready: state.cards.length * 2,
      failed: 0,
      bytes: 128_000,
      indexing: false,
      cards_done: state.cards.length,
      cards_total: state.cards.length,
      cards_failed: 0,
    });
  }
  if (path === "/api/v1/library/annotations") {
    return jsonResponse({
      cards: state.cards.map((c) => ({
        card_id: c.card.id,
        pinned: c.annotation.pinned,
        visibility: c.annotation.visibility,
        has_notes: c.annotation.notes.length > 0,
        revision: c.annotation.revision,
      })),
    });
  }
  if (path === "/api/v1/library/contents") {
    const titles: ContentTitle[] = [];
    for (const seed of state.cards) {
      if (state.quarantineEnabled && seed.quarantined) continue;
      seed.chapters.forEach((ch, idx) =>
        titles.push({ card_id: seed.card.id, chapter: idx + 1, track: 1, title: ch.title }),
      );
    }
    return jsonResponse({
      titles,
      indexed_cards: state.cards.length,
      total_cards: state.cards.length,
      truncated: false,
    });
  }
  if (path === "/api/v1/library/streams") {
    return jsonResponse({
      cards: state.cards
        .filter((c) => c.stream)
        .map((c) => ({
          card_id: c.card.id,
          streams: 1,
          problems: 0,
          unchecked: 0,
          checked_at: state.now - 3_600_000,
          played_at: state.now - 1_800_000,
        })),
    });
  }
  if (path === "/api/v1/library/quarantine/cards") {
    return jsonResponse({ cards: state.cards.filter((c) => c.quarantined).map((c) => c.card) });
  }
  return null;
}

async function handleListenersRoutes(
  state: DemoState,
  path: string,
  method: string,
  init?: RequestInit,
): Promise<Response | null> {
  if (path === "/api/v1/listeners" && method === "GET") {
    return jsonResponse({
      listeners: state.listeners,
      cards: state.cards.map((c) => c.listenerCard),
      max_profiles: 8,
      max_favourites: 500,
    });
  }
  if (path === "/api/v1/listeners" && method === "POST") {
    const body = await readJSONBody(init);
    const created = {
      id: ++state.nextId,
      name: String(body["name"] ?? "Listener"),
      colour: String(body["colour"] ?? "sage"),
      players: Array.isArray(body["players"]) ? body["players"].map(String) : [],
      revision: 1,
    };
    state.listeners.push(created);
    return jsonResponse(created, 201);
  }
  if (path.startsWith("/api/v1/listeners/") && method === "DELETE") {
    const id = Number(path.split("/").pop());
    state.listeners = state.listeners.filter((l) => l.id !== id);
    return noContent();
  }
  return null;
}

async function applyQuarantineUpdate(state: DemoState, init?: RequestInit): Promise<Response> {
  const body = await readJSONBody(init);
  if (typeof body["enabled"] === "boolean") state.quarantineEnabled = body["enabled"];
  if (Array.isArray(body["release"])) {
    for (const rel of body["release"]) {
      const id = String((rel as Record<string, unknown>)["id"] ?? "");
      const seed = state.cards.find((c) => c.card.id === id);
      if (seed) seed.quarantined = false;
    }
  }
  return jsonResponse(buildLibraryPayload(state));
}

async function handleLibraryMutations(
  state: DemoState,
  path: string,
  method: string,
  init?: RequestInit,
): Promise<Response | null> {
  if (path === "/api/v1/library/sync" && method === "POST")
    return jsonResponse(buildLibraryPayload(state));
  if (path === "/api/v1/library/quarantine" && method === "PUT")
    return applyQuarantineUpdate(state, init);
  if (path !== "/api/v1/library/visibility" || method !== "PUT") return null;
  const body = await readJSONBody(init);
  const vis = body["visibility"] === "archived" ? "archived" : "library";
  const items = Array.isArray(body["cards"]) ? body["cards"] : [];
  for (const raw of items) {
    const id = String((raw as Record<string, unknown>)["card_id"] ?? "");
    const seed = state.cards.find((c) => c.card.id === id);
    if (seed) {
      seed.annotation.visibility = vis;
      seed.annotation.revision += 1;
    }
  }
  return jsonResponse({ ok: true });
}

export async function handleLibraryRoutes(
  state: DemoState,
  path: string,
  method: string,
  init?: RequestInit,
): Promise<Response | null> {
  if (method === "GET") {
    const hit = handleLibraryGets(state, path);
    if (hit) return hit;
  }
  return (
    (await handleLibraryMutations(state, path, method, init)) ??
    (await handleListenersRoutes(state, path, method, init)) ??
    (await handleCardRoute(state, path, method, init))
  );
}
