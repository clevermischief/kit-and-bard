// Cover, Studio media, local upload and system route handlers for studio.kitandbard.com.
import type { BuilderCoverDesign, BuilderCoverSeries } from "../api/types.gen";
import { errorResponse, jsonResponse, noContent, readJSONBody } from "../demo/http";
import { HOSTED_STUDIO_VERSION, tidyTrackTitle } from "./planner";
import { LOCAL_UPLOAD_ORIGIN, type HostedStudioState, type StudioIndex } from "./state";
import { decodeBase64, sha256Hex } from "./storage";

function blobResponse(bytes: Uint8Array, contentType: string): Response {
  return new Response(bytes as unknown as BodyInit, {
    status: 200,
    headers: { "Content-Type": contentType },
  });
}

function listCoverSeries(idx: StudioIndex): BuilderCoverSeries[] {
  const series: BuilderCoverSeries[] = [];
  const seen = new Set<string>();
  for (const c of idx.covers) {
    const mark = c.design.mark;
    if (mark?.name && !seen.has(mark.name)) {
      seen.add(mark.name);
      series.push({
        name: mark.name,
        kind: mark.kind,
        at: mark.at,
        colour: mark.colour,
        font: mark.font,
      });
    }
  }
  return series;
}

async function handleCoverGets(
  state: HostedStudioState,
  idx: StudioIndex,
  path: string,
): Promise<Response | null> {
  if (path === "/api/v1/builder/cover-series")
    return jsonResponse({ series: listCoverSeries(idx) });
  const picMatch = /^\/api\/v1\/builder\/cover-pictures\/([0-9a-f]{64})$/.exec(path);
  if (picMatch?.[1]) {
    const blob = await state.store.getBlob(`coverpic:${picMatch[1]}`);
    return blob
      ? blobResponse(blob.bytes, blob.contentType)
      : errorResponse("cover_not_found", 404);
  }
  const coverImg = /^\/api\/v1\/builder\/covers\/(\d+)\/image$/.exec(path);
  if (coverImg?.[1]) {
    const blob = await state.store.getBlob(`cover:${coverImg[1]}`);
    return blob
      ? blobResponse(blob.bytes, blob.contentType)
      : errorResponse("cover_not_found", 404);
  }
  const coverGet = /^\/api\/v1\/builder\/covers\/(\d+)$/.exec(path);
  if (coverGet?.[1]) {
    const rec = idx.covers.find((c) => c.id === Number(coverGet[1]));
    if (!rec) return errorResponse("cover_not_found", 404);
    return jsonResponse({
      cover: `kept:${rec.id}`,
      image: `/api/v1/builder/covers/${rec.id}/image`,
      design: rec.design,
    });
  }
  return null;
}

export async function handleCoverRoutes(
  state: HostedStudioState,
  path: string,
  method: string,
  init?: RequestInit,
): Promise<Response | null> {
  const idx = await state.load();
  if (method === "GET") return handleCoverGets(state, idx, path);
  if (path === "/api/v1/builder/cover-pictures" && method === "POST") {
    const body = await readJSONBody(init);
    const bytes = decodeBase64(String(body["data"] ?? ""));
    const digest = await sha256Hex(bytes);
    state.store.putBlob(`coverpic:${digest}`, bytes, "image/webp");
    await state.save();
    return jsonResponse({ picture: digest }, 201);
  }
  if (path === "/api/v1/builder/covers" && method === "POST") {
    const body = await readJSONBody(init);
    const id = idx.nextId++;
    const design = body["design"] as BuilderCoverDesign;
    state.store.putBlob(`cover:${id}`, decodeBase64(String(body["image"] ?? "")), "image/jpeg");
    idx.covers.unshift({ id, design, created_at: Date.now() });
    await state.save();
    return jsonResponse(
      { cover: `kept:${id}`, image: `/api/v1/builder/covers/${id}/image`, design },
      201,
    );
  }
  return null;
}

function mediaListResponse(idx: StudioIndex): Response {
  const used = idx.media.reduce((sum, item) => sum + item.bytes, 0);
  return jsonResponse({
    available: true,
    enabled: idx.mediaEnabled,
    limit_bytes: idx.mediaLimitBytes,
    used_bytes: used,
    items: idx.media,
  });
}

async function handleMediaItem(
  state: HostedStudioState,
  idx: StudioIndex,
  path: string,
  method: string,
): Promise<Response | null> {
  const mediaFile = /^\/api\/v1\/studio\/media\/(\d+)\/file$/.exec(path);
  if (mediaFile?.[1] && method === "GET") {
    const blob = await state.store.getBlob(`media:${mediaFile[1]}`);
    return blob
      ? blobResponse(blob.bytes, blob.contentType)
      : errorResponse("media_not_found", 404);
  }
  const mediaDel = /^\/api\/v1\/studio\/media\/(\d+)$/.exec(path);
  if (mediaDel?.[1] && method === "DELETE") {
    const id = Number(mediaDel[1]);
    idx.media = idx.media.filter((item) => item.id !== id);
    state.store.deleteBlob(`media:${id}`);
    await state.save();
    return noContent();
  }
  return null;
}

export async function handleMediaRoutes(
  state: HostedStudioState,
  url: URL,
  method: string,
  init?: RequestInit,
): Promise<Response | null> {
  const idx = await state.load();
  const path = url.pathname;
  if (path === "/api/v1/studio/media" && method === "GET") return mediaListResponse(idx);
  if (path === "/api/v1/studio/media" && method === "POST") {
    return addMedia(state, url, init);
  }
  if (path === "/api/v1/studio/media/settings" && method === "PUT") {
    return updateSettings(state, idx, init);
  }
  return handleMediaItem(state, idx, path, method);
}

async function finishLocalUpload(
  state: HostedStudioState,
  uploadId: string,
  init?: RequestInit,
): Promise<Response> {
  const body = await readJSONBody(init);
  const slot = state.uploads.get(uploadId);
  if (!slot?.bytes?.length) return errorResponse("upload_not_found", 404);
  const bytes = slot.bytes;
  const sha = await sha256Hex(bytes);
  const ext =
    String(body["filename"] ?? "audio.mp3")
      .split(".")
      .pop()
      ?.toLowerCase() ?? "mp3";
  slot.upload = {
    id: uploadId,
    title: tidyTrackTitle(String(body["filename"] ?? "Track")),
    state: "ready",
    audio: {
      sha256: sha,
      format: ext === "wav" ? "wav" : "mp3",
      duration: Math.max(1, Math.round(bytes.byteLength / 16000)),
      file_size: bytes.byteLength,
      loudnorm: body["loudnorm"] === true,
    },
    error: "",
  };
  delete slot.bytes;
  state.uploads.set(uploadId, slot);
  return jsonResponse(slot.upload);
}

export async function handleUploadRoutes(
  state: HostedStudioState,
  path: string,
  method: string,
  init?: RequestInit,
): Promise<Response | null> {
  if (path === "/api/v1/builder/upload-url" && method === "POST") {
    const uploadId = crypto.randomUUID();
    state.uploads.set(uploadId, {});
    return jsonResponse({
      upload_id: uploadId,
      upload_url: `${LOCAL_UPLOAD_ORIGIN}/upload/${uploadId}`,
    });
  }
  const sentMatch = /^\/api\/v1\/builder\/uploads\/([^/]+)\/sent$/.exec(path);
  if (sentMatch?.[1] && method === "POST")
    return finishLocalUpload(state, decodeURIComponent(sentMatch[1]), init);
  const getUpload = /^\/api\/v1\/builder\/uploads\/([^/]+)$/.exec(path);
  if (getUpload?.[1] && method === "GET") {
    const slot = state.uploads.get(decodeURIComponent(getUpload[1]));
    return slot?.upload ? jsonResponse(slot.upload) : errorResponse("upload_not_found", 404);
  }
  return null;
}

function studioSupportPayload(): unknown {
  return {
    version: HOSTED_STUDIO_VERSION,
    edition: "community",
    license: "AGPL-3.0-only",
    source_url: "https://github.com/clevermischief/kit-and-bard",
    modules: [{ module: "studio", version: HOSTED_STUDIO_VERSION }],
    platform: "browser-hosted-studio",
    go_version: "none",
    auth_mode: "none",
    https: true,
    ready: true,
    storage: "indexeddb+opfs",
    storage_layout: "browser-local",
    schemas: [{ store: "hosted_studio", version: 1 }],
    account: "not_required",
    studio_account: "local",
    health_state: "ok",
    dependencies: [],
    helpers: { seven_zip: false, ffmpeg: false, studio_media: true, review_encoder: false },
    players: [],
    request_id: "hosted-studio",
  };
}

function studioStaticPayloads(now: number): Record<string, unknown> {
  return {
    "/api/v1/auth/me": { id: 0, name: "", role: "admin" },
    "/api/v1/setup/status": {
      modules: ["studio"],
      auth_mode: "none",
      needs_claim: false,
      yoto_configured: false,
      studio_configured: true,
      callback_url: "",
      https: true,
      paste_callback: false,
    },
    "/api/v1/yoto/account": { status: "not_required", studio: "ok" },
    "/api/v1/system/status": {
      ready: true,
      storage: "ok",
      web: "hosted",
      authentication: "none",
      account: "not_required",
      studio_account: "ok",
      needs_admin: false,
    },
    "/api/v1/system/health": {
      verdict: { state: "ok", cause: "", detail: "", grant: "", since: now, checked_at: now },
      resolvers: [],
      away: "",
    },
    "/api/v1/builder/icons": {
      icons: [],
      yoto_read_at: 0,
      uploads_read_at: 0,
      images_read: 0,
      images_total: 0,
      indexing: false,
      indexed_at: now,
    },
    "/api/v1/builder/library": { cards: [], uploads: [], indexing: false, indexed_at: now },
    "/api/v1/services": { services: [], max: 0 },
  };
}

export async function handleStudioSystemRoutes(
  state: HostedStudioState,
  path: string,
  method: string,
): Promise<Response | null> {
  if (method !== "GET") return null;
  const staticHit = studioStaticPayloads(Date.now())[path];
  if (staticHit !== undefined) return jsonResponse(staticHit);
  if (path === "/api/v1/data/summary") {
    const idx = await state.load();
    const mediaBytes = idx.media.reduce((s, m) => s + m.bytes, 0);
    return jsonResponse({
      modules: ["studio"],
      history_retention_days: 0,
      battery_retention_days: 0,
      battery_enabled: false,
      studio_media_enabled: idx.mediaEnabled,
      items: [
        {
          kind: "studio_drafts",
          count: idx.drafts.length,
          oldest_at: 0,
          bytes: 0,
          retention_days: 0,
        },
        {
          kind: "studio_media",
          count: idx.media.length,
          oldest_at: 0,
          bytes: mediaBytes,
          retention_days: 0,
        },
      ],
      players: [],
    });
  }
  if (path === "/api/v1/system/support") return jsonResponse(studioSupportPayload());
  return null;
}

async function updateSettings(state: HostedStudioState, idx: StudioIndex, init?: RequestInit) {
  const body = await readJSONBody(init);
  idx.mediaEnabled = body["enabled"] !== false;
  const limit = body["limit_bytes"] ?? 0;
  if (typeof limit !== "number" || !Number.isSafeInteger(limit) || limit < 0)
    return errorResponse("media_invalid", 400);
  idx.mediaLimitBytes = limit;
  await state.save();
  return mediaListResponse(idx);
}

async function addMedia(state: HostedStudioState, url: URL, init?: RequestInit) {
  const blob = init?.body instanceof Blob ? init.body : new Blob([]);
  const bytes = new Uint8Array(await blob.arrayBuffer());
  const item = await state.saveMediaBlob(
    bytes,
    url.searchParams.get("kind") ?? "audio",
    url.searchParams.get("name") ?? "file",
    new Headers(init?.headers).get("Content-Type") || blob.type || "application/octet-stream",
  );
  return jsonResponse(item, 201);
}
