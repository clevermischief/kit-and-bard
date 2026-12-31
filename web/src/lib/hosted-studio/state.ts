// Core IndexedDB + OPFS state container and Draft/Drawing route handlers for studio.kitandbard.com.
import type {
  BuilderCoverDesign,
  BuilderDrawing,
  BuilderUpload,
  StudioMediaItem,
} from "../api/types.gen";
import { decodeDraft } from "../builder";
import { errorResponse, jsonResponse, noContent, readJSONBody } from "../demo/http";
import {
  buildDraftSummary,
  buildDraftView,
  DEFAULT_BUILDER_LIMITS,
  type StoredDraftRecord,
} from "./planner";
import { createSampleStoryClipWAV } from "./sample-audio";
import { StudioLocalStore } from "./storage";

export const LOCAL_UPLOAD_ORIGIN = "https://local-studio.invalid";

export interface StoredCoverRecord {
  id: number;
  design: BuilderCoverDesign;
  created_at: number;
}

export interface StudioIndex {
  schemaVersion: number;
  nextId: number;
  drafts: StoredDraftRecord[];
  drawings: BuilderDrawing[];
  covers: StoredCoverRecord[];
  media: StudioMediaItem[];
  mediaEnabled: boolean;
  mediaLimitBytes: number;
}

export interface LocalUploadSlot {
  bytes?: Uint8Array;
  contentType?: string;
  upload?: BuilderUpload;
}

function emptyIndex(): StudioIndex {
  return {
    schemaVersion: 1,
    nextId: 1,
    drafts: [],
    drawings: [],
    covers: [],
    media: [],
    mediaEnabled: true,
    mediaLimitBytes: 0,
  };
}

export class HostedStudioState {
  readonly store: StudioLocalStore;
  readonly uploads = new Map<string, LocalUploadSlot>();
  #index: StudioIndex | null = null;

  constructor(store = new StudioLocalStore()) {
    this.store = store;
  }

  async exclusive<T>(work: () => Promise<T>): Promise<T> {
    return this.store.exclusive(async () => {
      this.#index = null;
      try {
        return await work();
      } finally {
        this.#index = null;
      }
    });
  }

  async load(): Promise<StudioIndex> {
    if (this.#index) return this.#index;
    const saved = await this.store.getJSON<StudioIndex>("studio_index");
    if (saved && saved.schemaVersion !== 1) throw new Error("storage_version");
    this.#index = saved ?? emptyIndex();
    return this.#index;
  }

  async save(): Promise<void> {
    if (!this.#index) return;
    await this.store.putJSON("studio_index", this.#index);
  }

  async storeUploadedBytes(
    uploadId: string,
    bytes: Uint8Array,
    contentType: string,
  ): Promise<void> {
    const slot = this.uploads.get(uploadId) ?? {};
    slot.bytes = bytes;
    slot.contentType = contentType;
    this.uploads.set(uploadId, slot);
  }

  async addSampleStoryClip(): Promise<StudioMediaItem> {
    const idx = await this.load();
    const existing = idx.media.find((item) => item.name === "01 - Woodland Chimes (Sample).wav");
    if (existing) return existing;
    const clip = createSampleStoryClipWAV();
    return this.saveMediaBlob(clip.bytes, "audio", clip.name, "audio/wav");
  }

  async saveMediaBlob(
    bytes: Uint8Array,
    kind: string,
    name: string,
    contentType: string,
  ): Promise<StudioMediaItem> {
    const idx = await this.load();
    if (!idx.mediaEnabled) throw new Error("media_off");
    const used = idx.media.reduce((sum, m) => sum + m.bytes, 0);
    if (idx.mediaLimitBytes > 0 && used + bytes.length > idx.mediaLimitBytes)
      throw new Error("media_full");
    if (!bytes.length) throw new Error("media_invalid");
    const id = idx.nextId++;
    const now = Date.now();
    this.store.putBlob(`media:${id}`, bytes, contentType);
    const item: StudioMediaItem = {
      id,
      kind,
      name,
      content_type: contentType,
      bytes: bytes.byteLength,
      created_at: now,
      used_at: now,
      url: `/api/v1/studio/media/${id}/file`,
    };
    idx.media.unshift(item);
    await this.save();
    return item;
  }

  async handleDrafts(path: string, method: string, init?: RequestInit): Promise<Response | null> {
    const idx = await this.load();
    if (path === "/api/v1/builder/drafts" && method === "GET") {
      return jsonResponse({
        drafts: idx.drafts.map(buildDraftSummary),
        limits: DEFAULT_BUILDER_LIMITS,
        numerals: [],
        added: [],
        fitting: false,
        fetching: false,
      });
    }
    if (path === "/api/v1/builder/drafts" && method === "POST") {
      const body = await readJSONBody(init);
      const rec: StoredDraftRecord = {
        id: idx.nextId++,
        revision: 1,
        updated_at: Date.now(),
        draft: decodeDraft(body["draft"]),
      };
      idx.drafts.unshift(rec);
      await this.save();
      return jsonResponse(buildDraftView(rec), 201);
    }
    return this.#handleDraftItem(idx, path, method, init);
  }

  async #handleDraftItem(
    idx: StudioIndex,
    path: string,
    method: string,
    init?: RequestInit,
  ): Promise<Response | null> {
    const m = /^\/api\/v1\/builder\/drafts\/(\d+)(?:\/(publish))?$/.exec(path);
    if (!m?.[1]) return null;
    const id = Number(m[1]);
    const rec = idx.drafts.find((d) => d.id === id);
    if (!rec) return errorResponse("draft_not_found", 404);
    if (m[2] === "publish" && method === "POST") return errorResponse("yoto_sign_in_required", 409);
    if (method === "GET") return jsonResponse(buildDraftView(rec));
    if (method === "PUT") {
      const body = await readJSONBody(init);
      if (body["revision"] !== rec.revision) return errorResponse("draft_changed", 409);
      rec.draft = decodeDraft(body["draft"]);
      rec.revision += 1;
      rec.updated_at = Date.now();
      await this.save();
      return jsonResponse(buildDraftView(rec));
    }
    if (method === "DELETE") {
      idx.drafts = idx.drafts.filter((d) => d.id !== id);
      await this.save();
      return noContent();
    }
    return null;
  }

  async handleDrawings(path: string, method: string, init?: RequestInit): Promise<Response | null> {
    const idx = await this.load();
    if (path === "/api/v1/builder/drawings" && method === "GET") {
      return jsonResponse({
        drawings: idx.drawings.map(({ id, revision, name, kind, updated_at, preview }) => ({
          id,
          revision,
          name,
          kind,
          updated_at,
          preview,
        })),
        max: 200,
      });
    }
    if (path === "/api/v1/builder/drawings" && method === "POST") {
      const body = await readJSONBody(init);
      const created: BuilderDrawing = {
        id: idx.nextId++,
        revision: 1,
        name: String(body["name"] ?? "Untitled icon"),
        kind: body["kind"] === "moving" ? "moving" : "still",
        gif: typeof body["gif"] === "string" ? body["gif"] : "",
        updated_at: Date.now(),
        preview: String(body["preview"] ?? ""),
        side: Number(body["side"] ?? 16),
        active: Number(body["active"] ?? 0),
        layers: Array.isArray(body["layers"]) ? (body["layers"] as BuilderDrawing["layers"]) : [],
      };
      idx.drawings.unshift(created);
      await this.save();
      return jsonResponse(created, 201);
    }
    return this.#handleDrawingItem(idx, path, method, init);
  }

  async #handleDrawingItem(
    idx: StudioIndex,
    path: string,
    method: string,
    init?: RequestInit,
  ): Promise<Response | null> {
    const m = /^\/api\/v1\/builder\/drawings\/(\d+)$/.exec(path);
    if (!m?.[1]) return null;
    const id = Number(m[1]);
    const rec = idx.drawings.find((d) => d.id === id);
    if (!rec) return errorResponse("drawing_not_found", 404);
    if (method === "GET") return jsonResponse(rec);
    if (method === "PUT") {
      const body = await readJSONBody(init);
      if (body["revision"] !== rec.revision) return errorResponse("drawing_changed", 409);
      rec.name = String(body["name"] ?? rec.name);
      rec.kind = body["kind"] === "moving" ? "moving" : "still";
      rec.gif = typeof body["gif"] === "string" ? body["gif"] : "";
      rec.preview = String(body["preview"] ?? rec.preview);
      rec.side = Number(body["side"] ?? rec.side);
      rec.active = Number(body["active"] ?? rec.active);
      rec.layers = Array.isArray(body["layers"])
        ? (body["layers"] as BuilderDrawing["layers"])
        : rec.layers;
      rec.revision += 1;
      rec.updated_at = Date.now();
      await this.save();
      return jsonResponse(rec);
    }
    if (method === "DELETE") {
      idx.drawings = idx.drawings.filter((d) => d.id !== id);
      await this.save();
      return noContent();
    }
    return null;
  }
}
