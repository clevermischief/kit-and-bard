// The list of drafts on Studio's first page: each draft with its cover and how
// its audio stands, the limits the editor works with, Yoto's numeral icons and the
// cards the server added by itself.
import { record } from "./api";
import type {
  BuilderAdded,
  BuilderDraftList,
  BuilderDraftSummary,
  BuilderIcon,
  BuilderLimits,
} from "./api/types.gen";
import { call, coverImage, flag, integer, list, MAX_ID, text } from "./builder";
import { m } from "./paraglide/messages.js";

function decodeLimits(value: unknown): BuilderLimits {
  const row = record(value);
  return {
    tracks: integer(row["tracks"], 1, 10000),
    track_seconds: integer(row["track_seconds"], 1, MAX_ID),
    card_seconds: integer(row["card_seconds"], 1, MAX_ID),
    upload_bytes: integer(row["upload_bytes"], 1, MAX_ID),
    card_bytes: integer(row["card_bytes"], 1, MAX_ID),
    title_max: integer(row["title_max"], 1, 10000),
    label_max: integer(row["label_max"], 1, 1000),
    max_items: integer(row["max_items"], 1, 10000),
  };
}

// decodeNumeral is one of Yoto's numeral icons, or an empty pair for a number it lacks.
function decodeNumeral(value: unknown): BuilderIcon {
  const row = record(value),
    icon = text(row["icon"], 200),
    url = text(row["url"], 200);
  if (
    (icon !== "" && !/^yoto:#[A-Za-z0-9_-]{1,128}$/.test(icon)) ||
    (url !== "" && !url.startsWith("/api/v1/artwork/"))
  )
    throw new Error("invalid_response");
  return { icon, url };
}

// decodeSummary reads one draft of the list. An older server sends no cover or status: the
// draft is then shown without them.
function decodeSummary(value: unknown): BuilderDraftSummary {
  const d = record(value);
  return {
    id: integer(d["id"], 1, MAX_ID),
    revision: integer(d["revision"], 1, MAX_ID),
    updated_at: integer(d["updated_at"], 0, MAX_ID),
    title: text(d["title"], 2000),
    items: integer(d["items"], 0, 1000),
    cards: integer(d["cards"], 0, 1000),
    editing: d["editing"] === true,
    cover_image: coverImage(d["cover_image"] ?? ""),
    waiting: integer(d["waiting"] ?? 0, 0, 100000),
    failed: integer(d["failed"] ?? 0, 0, 100000),
    ready: flag(d["ready"] ?? false),
    auto_add: flag(d["auto_add"] ?? false),
    add_failed: text(d["add_failed"] ?? "", 40),
  };
}

function decodeAdded(value: unknown): BuilderAdded {
  const row = record(value);
  return {
    draft: integer(row["draft"], 1, MAX_ID),
    library_sync_failed: row["library_sync_failed"] === true,
    titles: list(row["titles"], 1000, (title) => text(title, 2000)),
    at: integer(row["at"], 0, MAX_ID),
  };
}

export function decodeDraftList(value: unknown): BuilderDraftList {
  const row = record(value);
  return {
    limits: decodeLimits(row["limits"]),
    numerals: list(row["numerals"] ?? [], 100, decodeNumeral),
    drafts: list(row["drafts"], 1000, decodeSummary),
    added: list(row["added"] ?? [], 100, decodeAdded),
    fitting: row["fitting"] === true,
    fetching: row["fetching"] === true,
  };
}

export async function getDrafts(): Promise<BuilderDraftList> {
  return decodeDraftList(await call("/api/v1/builder/drafts", "GET"));
}

export type DraftTone = "error" | "busy" | "ok" | "";

// draftStatus is the one line a draft's row says about its audio, and how it should look:
// what needs the parent first, then what is on its way, then that it is ready.
export function draftStatus(d: BuilderDraftSummary): { text: string; tone: DraftTone } {
  if (d.add_failed) return { text: m.studio_draft_add_failed(), tone: "error" };
  if (d.failed > 0)
    return {
      text:
        d.failed === 1 ? m.studio_draft_failed_one() : m.studio_draft_failed({ count: d.failed }),
      tone: "error",
    };
  if (d.waiting > 0) {
    const waiting =
      d.waiting === 1 ? m.studio_draft_waiting_one() : m.studio_draft_waiting({ count: d.waiting });
    return { text: d.auto_add ? `${waiting} ${m.studio_draft_auto()}` : waiting, tone: "busy" };
  }
  if (d.ready)
    return {
      text: d.editing
        ? m.studio_draft_ready_update()
        : d.auto_add
          ? m.studio_draft_adding()
          : m.studio_draft_ready(),
      tone: "ok",
    };
  return { text: m.studio_draft_unfinished(), tone: "" };
}

// The cards the server added by itself are shown until this browser has been told of them.
// What it has seen is the time of the newest one, kept in the browser.
const SEEN_KEY = "kb.studio.added-seen";

function seenUntil(): number {
  try {
    const seen = Number(localStorage.getItem(SEEN_KEY) ?? "0");
    return Number.isFinite(seen) ? seen : 0;
  } catch {
    return 0; // storage is switched off: every card of the last day is shown again
  }
}

// unseenAdded are the cards added since this browser last said it had seen them.
export function unseenAdded(added: readonly BuilderAdded[]): BuilderAdded[] {
  const seen = seenUntil();
  return added.filter((a) => a.at > seen);
}

// sawAdded remembers that the parent has been told of these cards.
export function sawAdded(added: readonly BuilderAdded[]): void {
  const newest = Math.max(seenUntil(), ...added.map((a) => a.at));
  try {
    localStorage.setItem(SEEN_KEY, String(newest));
  } catch {
    /* storage is switched off: they are shown again next time */
  }
}

// addedTitles are the titles of the cards one draft became, or undefined when the server did
// not add it.
export function addedTitles(list: BuilderDraftList, draft: number): string | undefined {
  return list.added.find((a) => a.draft === draft)?.titles.join(", ");
}
