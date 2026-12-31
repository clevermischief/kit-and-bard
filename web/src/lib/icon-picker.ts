// The Studio icon picker: every static icon the server offers, from the household's
// own cards, Yoto's named icons and this account's uploads, folded and grouped by pixels
//; and a web icon's address, checked by the server as a player would fetch it.
import { record } from "./api";
import type {
  BuilderIconChoice,
  BuilderIconList,
  BuilderIconUse,
  BuilderWebIconCheck,
} from "./api/types.gen";
import { BuilderError } from "./builder";
import { matchesSearch, searchTerms } from "./library";

const MAX_ID = Number.MAX_SAFE_INTEGER;
const SOURCES = ["cards", "yoto", "uploads", "library"] as const;
export type IconSource = (typeof SOURCES)[number];
export type IconTab = IconSource | "web";
export const ICON_TABS: readonly IconTab[] = [...SOURCES, "web"];
// The icon browser's choices: every source or one, still or moving, and the order.
export const ICON_FILTER_SOURCES = ["all", "uploads", "cards", "library", "yoto"] as const;
export type IconFilterSource = (typeof ICON_FILTER_SOURCES)[number];
export const ICON_KINDS = ["all", "still", "moving"] as const;
export type IconKind = (typeof ICON_KINDS)[number];
export const ICON_SORTS = ["used", "least", "az", "za", "newest", "oldest"] as const;
export type IconSort = (typeof ICON_SORTS)[number];
export interface IconView {
  source: IconFilterSource;
  kind: IconKind;
  sort: IconSort;
  query: string;
}
export const WEB_ICON_STATES = ["ok", "unavailable", "not_image"] as const;
const WEB_ICON_WARNINGS = ["not_png_or_gif", "not_16x16"] as const;
const PREVIEW_TYPES = ["image/png", "image/gif", "image/jpeg", "image/webp", "image/bmp"];

function str(value: unknown, max: number, allowed?: readonly string[]): string {
  if (typeof value !== "string" || value.length > max || (allowed && !allowed.includes(value)))
    throw new Error("invalid_response");
  return value;
}

function num(value: unknown, max = MAX_ID): number {
  if (typeof value !== "number" || !Number.isSafeInteger(value) || value < 0 || value > max)
    throw new Error("invalid_response");
  return value;
}

function strings(value: unknown, max: number, each: (v: unknown) => string): string[] {
  if (!Array.isArray(value) || value.length > max) throw new Error("invalid_response");
  return value.map(each);
}

const ref = (v: unknown): string => {
  const s = str(v, 200);
  if (!/^yoto:#[A-Za-z0-9_-]{1,128}$/.test(s)) throw new Error("invalid_response");
  return s;
};

// localImage accepts only this server's artwork addresses, so no other host is contacted.
function localImage(value: unknown): string {
  const url = str(value, 200);
  if (url !== "" && !url.startsWith("/api/v1/artwork/")) throw new Error("invalid_response");
  return url;
}

function decodeUse(value: unknown): BuilderIconUse {
  const row = record(value);
  return {
    card_id: str(row["card_id"], 32),
    card_title: str(row["card_title"], 2000),
    title: str(row["title"], 2000),
  };
}

function decodeChoice(value: unknown): BuilderIconChoice {
  const row = record(value);
  const uses = row["uses"];
  if (!Array.isArray(uses) || uses.length > 20) throw new Error("invalid_response");
  return {
    ref: ref(row["ref"]),
    title: str(row["title"], 800),
    sources: strings(row["sources"], 4, (v) => str(v, 10, SOURCES)),
    added_at: num(row["added_at"] ?? 0),
    image_url: localImage(row["image_url"]),
    count: num(row["count"]),
    uses: uses.map(decodeUse),
    same_as: strings(row["same_as"], 1000, ref),
    group: num(row["group"]),
    width: num(row["width"], 64),
    height: num(row["height"], 64),
    frames: num(row["frames"], 64),
  };
}

export function decodeIconList(value: unknown): BuilderIconList {
  const row = record(value);
  const icons = row["icons"];
  if (!Array.isArray(icons) || icons.length > 10000) throw new Error("invalid_response");
  return {
    icons: icons.map(decodeChoice),
    yoto_read_at: num(row["yoto_read_at"]),
    uploads_read_at: num(row["uploads_read_at"]),
    images_read: num(row["images_read"]),
    images_total: num(row["images_total"]),
    indexing: row["indexing"] === true,
    indexed_at: num(row["indexed_at"]),
  };
}

// decodeWebIconCheck accepts a preview only as a raster data: URL, so nothing scriptable or
// remote is ever put in the page.
export function decodeWebIconCheck(value: unknown): BuilderWebIconCheck {
  const row = record(value);
  const preview = str(row["preview"], 100000);
  if (preview !== "" && !PREVIEW_TYPES.some((t) => preview.startsWith(`data:${t};base64,`)))
    throw new Error("invalid_response");
  return {
    status: str(row["status"], 20, WEB_ICON_STATES),
    format: str(row["format"], 40),
    width: num(row["width"], 1 << 16),
    height: num(row["height"], 1 << 16),
    frames: num(row["frames"], 1 << 16),
    preview,
    home_network: row["home_network"] === true,
    warnings: strings(row["warnings"], 4, (v) => str(v, 30, WEB_ICON_WARNINGS)),
    checked_at: num(row["checked_at"]),
  };
}

async function call(path: string, init?: RequestInit): Promise<unknown> {
  const response = await fetch(path, { credentials: "same-origin", cache: "no-cache", ...init });
  if (!response.ok) {
    let code = "request_failed";
    try {
      const row = record(await response.json());
      if (typeof row["error"] === "string") code = row["error"];
    } catch {
      /* keep it */
    }
    throw new BuilderError(code);
  }
  return response.json();
}

// getIcons lets the browser revalidate: an unchanged list costs a 304.
export async function getIcons(): Promise<BuilderIconList> {
  return decodeIconList(await call("/api/v1/builder/icons"));
}

export async function checkWebIcon(url: string, fresh: boolean): Promise<BuilderWebIconCheck> {
  return decodeWebIconCheck(
    await call("/api/v1/builder/web-icons/check", {
      method: "POST",
      cache: "no-store",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ url, fresh }),
    }),
  );
}

// isWebAddress is what the server takes as a web icon: http or https, no spaces.
export function isWebAddress(value: string): boolean {
  return /^https?:\/\/[^\s/]+/i.test(value) && !/\s/.test(value) && value.length <= 2048;
}

// iconName is what a parent sees for an icon: Yoto's name, else the chapter title most
// cards using it share, else the card it is on.
export function iconName(icon: BuilderIconChoice): string {
  return icon.title || icon.uses[0]?.card_title || "";
}

// imageFor finds an icon's image on this server by any of its references.
export function imageFor(icons: readonly BuilderIconChoice[], wanted: string): string {
  return (
    icons.find((icon) => icon.ref === wanted || icon.same_as.includes(wanted))?.image_url ?? ""
  );
}

// browseIcons is the icons a view shows: matched by the search over names, chapter
// titles and card titles, kept to one source and to still or moving icons, then ordered.
// An unnamed icon, or one with no known date, goes last whichever way the list runs. Near-
// identical variants stay together, where the first of them falls.
export function browseIcons(
  icons: readonly BuilderIconChoice[],
  view: IconView,
): BuilderIconChoice[] {
  const terms = searchTerms(view.query);
  const kept = icons.filter(
    (icon) =>
      (view.source === "all" || icon.sources.includes(view.source)) &&
      (view.kind === "all" || (view.kind === "moving") === icon.frames > 1) &&
      (terms.length === 0 ||
        matchesSearch(
          [icon.title, ...icon.uses.flatMap((u) => [u.title, u.card_title])].join(" "),
          terms,
        )),
  );
  const sorted = kept
    .map((icon, i) => ({ icon, i }))
    .sort((a, b) => compareIcons(a.icon, b.icon, view.sort) || a.i - b.i)
    .map((x) => x.icon);
  return keepGroupsTogether(sorted);
}

// lastIfMissing puts an icon without the value (no name, no date) after one with it.
function lastIfMissing(a: unknown, b: unknown): number {
  return (a ? 0 : 1) - (b ? 0 : 1);
}

const byName = (a: BuilderIconChoice, b: BuilderIconChoice) =>
  lastIfMissing(iconName(a), iconName(b)) ||
  iconName(a).localeCompare(iconName(b), undefined, { sensitivity: "base", numeric: true });
const byDate = (a: BuilderIconChoice, b: BuilderIconChoice) =>
  lastIfMissing(a.added_at, b.added_at) || a.added_at - b.added_at;

const ORDERS: Record<IconSort, (a: BuilderIconChoice, b: BuilderIconChoice) => number> = {
  used: (a, b) => b.count - a.count,
  least: (a, b) => a.count - b.count,
  az: byName,
  za: (a, b) => lastIfMissing(iconName(a), iconName(b)) || -byName(a, b),
  newest: (a, b) => lastIfMissing(a.added_at, b.added_at) || b.added_at - a.added_at,
  oldest: byDate,
};

function compareIcons(a: BuilderIconChoice, b: BuilderIconChoice, sort: IconSort): number {
  return ORDERS[sort](a, b);
}

function keepGroupsTogether(sorted: BuilderIconChoice[]): BuilderIconChoice[] {
  const byGroup = new Map<number, BuilderIconChoice[]>();
  for (const icon of sorted)
    if (icon.group) byGroup.set(icon.group, [...(byGroup.get(icon.group) ?? []), icon]);
  const out: BuilderIconChoice[] = [],
    placed = new Set<number>();
  for (const icon of sorted) {
    if (!icon.group) {
      out.push(icon);
      continue;
    }
    if (placed.has(icon.group)) continue;
    placed.add(icon.group);
    out.push(...(byGroup.get(icon.group) ?? []));
  }
  return out;
}
