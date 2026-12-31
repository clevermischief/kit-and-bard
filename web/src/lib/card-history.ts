import { record } from "./api";
import type { BuilderLibraryCard } from "./api/types.gen";
import { libraryRequest } from "./builder-library";
import { m } from "./paraglide/messages.js";

export interface Edition {
  number: number;
  source: string;
  changed: number;
  seen: number;
  restored: number;
}
export interface Change {
  id: number;
  path: string[];
  category: string;
  kind: string;
  context: string;
  before: unknown;
  after: unknown;
  current: unknown;
  blocked: boolean;
  conflict: boolean;
  inherited: number;
}
export interface Comparison {
  before: Record<string, unknown>;
  after: Record<string, unknown>;
  changes: Change[];
  images: Record<string, string>;
}
export interface Selection {
  from: number;
  against: number;
  whole: boolean;
  changes: number[];
}
function integer(v: unknown): number {
  if (typeof v !== "number" || !Number.isSafeInteger(v) || v < 0)
    throw new Error("invalid_response");
  return v;
}
function string(v: unknown): string {
  if (typeof v !== "string") throw new Error("invalid_response");
  return v;
}
function array(v: unknown): unknown[] {
  if (!Array.isArray(v)) throw new Error("invalid_response");
  return v;
}
const root = (id: string) => `/api/v1/builder/library/${encodeURIComponent(id)}/history`;
export async function timeline(id: string) {
  const v = record(await libraryRequest(root(id), "GET"));
  return {
    bytes: integer(v["stored_bytes"]),
    editions: array(v["editions"] ?? []).map((item) => {
      const r = record(item);
      return {
        number: integer(r["number"]),
        source: string(r["source"]),
        changed: integer(r["changed_at"]),
        seen: integer(r["observed_at"]),
        restored: integer(r["restored_from"]),
      } satisfies Edition;
    }),
  };
}
function changes(raw: unknown): Change[] {
  return array(raw ?? []).map((item) => {
    const r = record(item);
    return {
      id: integer(r["id"]),
      path: array(r["path"]).map(string),
      category: string(r["category"]),
      kind: string(r["kind"]),
      context: string(r["context"] ?? ""),
      before: r["before"],
      after: r["after"],
      current: r["current"],
      blocked: r["blocked"] === true,
      conflict: r["conflict"] === true,
      inherited: integer(r["inherited"] ?? 0),
    };
  });
}
function localImages(raw: unknown) {
  const images: Record<string, string> = Object.create(null);
  for (const [k, url] of Object.entries(record(raw ?? {})))
    if (typeof url === "string" && /^\/api\/v1\/artwork\/[\w/-]+$/.test(url)) images[k] = url;
  return images;
}
export async function compare(
  id: string,
  before: number,
  after: number,
  other: string,
): Promise<Comparison> {
  const v = record(
    await libraryRequest(root(id) + "/compare", "POST", { before, after, other_card: other }),
  );
  return {
    before: record(v["before"]),
    after: record(v["after"]),
    changes: changes(v["changes"]),
    images: localImages(v["images"]),
  };
}
export async function restore(id: string, selection: Selection, expected = "", conflicts = false) {
  const action = expected ? "restore" : "preview";
  const v = record(
    await libraryRequest(root(id) + "/" + action, "POST", {
      ...selection,
      expected,
      accept_conflicts: conflicts,
    }),
  );
  return {
    expected: string(v["expected"]),
    changes: changes(v["changes"]),
    result: v["result"] ? record(v["result"]) : null,
    images: localImages(v["images"]),
  };
}
export function orderedCards(cards: BuilderLibraryCard[], filter: string, sort: string) {
  const filtered = cards.filter((c) => {
    if (filter === "archived") return c.archived;
    if (!c.editable || c.archived) return false;
    switch (filter) {
      case "revisions":
        return c.revision_count > 1;
      case "external":
        return c.external_changes;
      case "draft":
        return c.has_draft;
      default:
        return true;
    }
  });
  return filtered.sort((a, b) => {
    let n = 0;
    if (sort === "changed") n = (b.changed_at || b.updated_at) - (a.changed_at || a.updated_at);
    if (sort === "oldest")
      n = (a.changed_at || a.updated_at || Infinity) - (b.changed_at || b.updated_at || Infinity);
    if (sort === "count") n = b.revision_count - a.revision_count;
    return n || a.title.localeCompare(b.title) || a.id.localeCompare(b.id);
  });
}
const categories: Record<string, () => string> = {
  title: m.card_history_title,
  description: m.card_history_description,
  cover: m.card_history_cover,
  icons: m.card_history_icons,
  labels: m.card_history_labels,
  chapter_names: m.card_history_chapter_names,
  track_names: m.card_history_track_names,
  audio: m.card_history_audio,
  order: m.card_history_order,
  chapters: m.card_history_chapters,
  tracks: m.card_history_tracks,
  other: m.card_history_other,
};
export const categoryName = (s: string) => categories[s]?.() ?? s;
const sources: Record<string, () => string> = {
  baseline: m.card_history_baseline,
  studio: m.card_history_studio,
  sync: m.card_history_sync,
  legacy: m.card_history_legacy,
  restore: m.card_history_restored,
};
export const editionName = (e: Edition) =>
  m.card_history_edition({
    n: e.number,
    source: sources[e.source]?.() ?? e.source,
    date: new Date(e.changed || e.seen).toLocaleString(),
  }) + (e.restored ? " · " + m.card_history_from_number({ n: e.restored }) : "");
export const revisionCount = (n: number) =>
  n === 1 ? m.card_history_one_revision() : m.card_history_revisions({ count: n });
export const displayPath = (p: string[]) =>
  p
    .map((k) =>
      k === "\0audio" ? categoryName("audio") : k.startsWith("\0other:") ? k.slice(7) : k,
    )
    .join(" › ");
export function rowGroups(rows: Change[]) {
  const groups = new Map<string, number[]>();
  for (const r of rows) {
    for (const node of ["chapters", "tracks"]) {
      const i = r.path.indexOf(node);
      if (i < 0 || !r.path[i + 1]) continue;
      const name = displayPath(r.path.slice(0, i + 2));
      groups.set(name, [...(groups.get(name) ?? []), r.id]);
    }
  }
  return groups;
}

// Keep shared words readable when the two editions change only part of a name.
export function changedText(before: unknown, after: unknown) {
  if (typeof before !== "string" || typeof after !== "string" || before === after) return null;
  const a = before.match(/\s+|\S+/gu) ?? [],
    b = after.match(/\s+|\S+/gu) ?? [];
  let start = 0,
    end = 0;
  while (start < a.length && start < b.length && a[start] === b[start]) start++;
  while (
    end < a.length - start &&
    end < b.length - start &&
    a[a.length - 1 - end] === b[b.length - 1 - end]
  )
    end++;
  return {
    prefix: a.slice(0, start).join(""),
    left: a.slice(start, a.length - end).join(""),
    right: b.slice(start, b.length - end).join(""),
    suffix: a.slice(a.length - end).join(""),
  };
}
