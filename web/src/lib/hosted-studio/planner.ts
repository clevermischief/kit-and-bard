// Pure browser-side MYO draft validator and multi-card planner for studio.kitandbard.com.
import type {
  BuilderDraftSummary,
  BuilderDraftView,
  BuilderLimits,
  BuilderPart,
  Draft,
  Item,
  Problem,
} from "../api/types.gen";
import { isKeptCover, keptCoverImage } from "../cover-store";

export const HOSTED_STUDIO_VERSION = "0.1.0";

export const DEFAULT_BUILDER_LIMITS: BuilderLimits = {
  tracks: 100,
  track_seconds: 3600,
  card_seconds: 18000,
  upload_bytes: 100 * 1024 * 1024,
  card_bytes: 500 * 1024 * 1024,
  title_max: 200,
  label_max: 12,
  max_items: 100,
};

export interface StoredDraftRecord {
  id: number;
  revision: number;
  updated_at: number;
  draft: Draft;
}

function itemDuration(item: Item): number {
  if (item.tracks && item.tracks.length > 0) {
    return item.tracks.reduce((sum, t) => sum + (t.audio?.duration ?? 0), 0);
  }
  return item.audio?.duration ?? 0;
}

function itemBytes(item: Item): number {
  if (item.tracks && item.tracks.length > 0) {
    return item.tracks.reduce((sum, t) => sum + (t.audio?.file_size ?? 0), 0);
  }
  return item.audio?.file_size ?? 0;
}

function validateItems(draft: Draft, limits: BuilderLimits): Problem[] {
  const problems: Problem[] = [];
  if (!draft.title.trim()) problems.push({ item: 0, code: "title_missing" });
  if (draft.items.length === 0) problems.push({ item: 0, code: "no_items" });
  if (draft.items.length > limits.max_items) problems.push({ item: 0, code: "too_many_items" });

  draft.items.forEach((item, idx) => {
    if (!item.title.trim()) problems.push({ item: idx + 1, code: "item_title_missing" });
    if (item.audio && item.audio.duration > limits.track_seconds) {
      problems.push({ item: idx + 1, code: "track_too_long" });
    }
    if (item.audio && item.audio.file_size > limits.upload_bytes) {
      problems.push({ item: idx + 1, code: "track_too_large" });
    }
  });
  return problems;
}

export function planDraft(draft: Draft, limits = DEFAULT_BUILDER_LIMITS): BuilderPart[] {
  if (draft.items.length === 0) return [];
  const baseTitle = draft.title.trim() || "Untitled card";
  const parts: Array<{ items: number; seconds: number; bytes: number }> = [];
  let cur = { items: 0, seconds: 0, bytes: 0 };

  for (const item of draft.items) {
    const secs = itemDuration(item);
    const bytes = itemBytes(item);
    const wouldOverflow =
      cur.items > 0 &&
      (cur.items + 1 > limits.tracks ||
        cur.seconds + secs > limits.card_seconds ||
        cur.bytes + bytes > limits.card_bytes);
    if (wouldOverflow) {
      parts.push(cur);
      cur = { items: 0, seconds: 0, bytes: 0 };
    }
    cur.items += 1;
    cur.seconds += secs;
    cur.bytes += bytes;
  }
  if (cur.items > 0) parts.push(cur);

  return parts.map((p, idx) => ({
    number: idx + 1,
    of: parts.length,
    title: parts.length > 1 ? `${baseTitle} (${idx + 1} of ${parts.length})` : baseTitle,
    items: p.items,
    seconds: p.seconds,
    card_id: "",
  }));
}

export function draftCoverImage(cover: string | undefined): string {
  if (!cover) return "";
  if (isKeptCover(cover)) return keptCoverImage(cover);
  return "";
}

export function buildDraftView(rec: StoredDraftRecord): BuilderDraftView {
  const problems = validateItems(rec.draft, DEFAULT_BUILDER_LIMITS);
  const plan = planDraft(rec.draft, DEFAULT_BUILDER_LIMITS);
  return {
    id: rec.id,
    revision: rec.revision,
    updated_at: rec.updated_at,
    draft: rec.draft,
    plan,
    problems,
    icons: [],
    edit_card_id: "",
    cover_image: draftCoverImage(rec.draft.cover),
    card_cover: "",
    add_failed: "",
  };
}

export function buildDraftSummary(rec: StoredDraftRecord): BuilderDraftSummary {
  const problems = validateItems(rec.draft, DEFAULT_BUILDER_LIMITS);
  const plan = planDraft(rec.draft, DEFAULT_BUILDER_LIMITS);
  const waiting = rec.draft.items.filter((i) => Boolean(i.upload) && !i.audio).length;
  return {
    id: rec.id,
    revision: rec.revision,
    updated_at: rec.updated_at,
    title: rec.draft.title,
    items: rec.draft.items.length,
    cards: Math.max(1, plan.length),
    editing: false,
    cover_image: draftCoverImage(rec.draft.cover),
    waiting,
    failed: 0,
    ready: problems.length === 0 && waiting === 0,
    auto_add: Boolean(rec.draft.auto_add),
    add_failed: "",
  };
}

export function tidyTrackTitle(filename: string): string {
  return filename
    .replace(/\.[^.]+$/, "")
    .replace(/[_]+/g, " ")
    .replace(/^\d+\s*[-.)]\s*/, "")
    .trim();
}
