// Connected services: home services a parent connected in Settings so Studio can pick
// a title from one and get the address a player plays. It works with any program that
// answers the media-catalog profile. The server never returns a service's key or its full
// address, only its host; pictures come through this server, never from the service itself.
import { dashboardJSON, record } from "./api";
import type {
  ServiceConnection,
  ServiceInput,
  ServiceItem,
  ServiceItemDetail,
  ServiceItemPart,
  ServiceItems,
  ServiceList,
  ServiceListener,
  ServiceReportSettings,
  ServiceReportsView,
  ServiceSource,
  ServiceStream,
} from "./api/types.gen";

export const SERVICE_KINDS = ["audiobook", "music", "podcast", "radio", "video", "other"] as const;
export const SERVICE_LAYOUTS = ["single", "per_part"] as const;
// Why a call to a service failed, as the server names it; "ok" is a check that worked.
export const SERVICE_REASONS = [
  "unreachable",
  "timeout",
  "address_refused",
  "redirected",
  "key_refused",
  "not_granted",
  "not_found",
  "refused",
  "listener_unavailable",
  "unavailable",
  "bad_answer",
  "too_large",
  "not_a_service",
  "no_catalog",
  "key_unreadable",
] as const;
const STATUSES: readonly string[] = ["", "ok", ...SERVICE_REASONS];
const ID = /^[A-Za-z0-9._~-]{1,128}$/;
const MAX = Number.MAX_SAFE_INTEGER;

export class ServiceError extends Error {
  constructor(readonly code: string) {
    super(code);
  }
  // reason is why the service refused or did not answer, or "" for any other failure.
  get reason(): string {
    return this.code.startsWith("service_") ? this.code.slice("service_".length) : "";
  }
}

function text(value: unknown, max: number, allowed?: readonly string[]): string {
  if (typeof value !== "string" || value.length > max || (allowed && !allowed.includes(value)))
    throw new Error("invalid_response");
  return value;
}

function id(value: unknown, optional = false): string {
  if (optional && value === "") return "";
  if (typeof value !== "string" || !ID.test(value)) throw new Error("invalid_response");
  return value;
}

function integer(value: unknown, max = MAX): number {
  if (typeof value !== "number" || !Number.isSafeInteger(value) || value < 0 || value > max)
    throw new Error("invalid_response");
  return value;
}

function flag(value: unknown): boolean {
  if (typeof value !== "boolean") throw new Error("invalid_response");
  return value;
}

function list<T>(value: unknown, max: number, each: (item: unknown) => T): T[] {
  if (!Array.isArray(value) || value.length > max) throw new Error("invalid_response");
  return value.map(each);
}

// picture accepts only this server's own address for a service's picture, so the browser
// never asks the service, or anywhere else, for one.
function picture(value: unknown): string {
  const url = text(value, 400);
  if (
    url !== "" &&
    !/^\/api\/v1\/services\/\d+\/(items|sources)\/[A-Za-z0-9._~-]{1,128}\/(cover|icon)$/.test(url)
  )
    throw new Error("invalid_response");
  return url;
}

export function decodeConnection(value: unknown): ServiceConnection {
  const row = record(value);
  return {
    id: integer(row["id"]),
    name: text(row["name"], 60),
    host: text(row["host"], 255),
    features: list(row["features"], 16, (v) => text(v, 40)),
    has_key: flag(row["has_key"]),
    last_status: text(row["last_status"], 40, STATUSES),
    last_at: integer(row["last_at"]),
    last_ok_at: integer(row["last_ok_at"]),
    copies: flag(row["copies"]),
    reports: flag(row["reports"]),
  };
}

export function decodeServiceList(value: unknown): ServiceList {
  const row = record(value);
  return { services: list(row["services"], 64, decodeConnection), max: integer(row["max"], 64) };
}

function decodeSource(value: unknown): ServiceSource {
  const row = record(value);
  return {
    id: id(row["id"]),
    name: text(row["name"], 100),
    kinds: list(row["kinds"], 6, (v) => text(v, 20, SERVICE_KINDS)),
    icon_url: picture(row["icon_url"]),
  };
}

export function decodeSources(value: unknown): ServiceSource[] {
  return list(record(value)["sources"], 100, decodeSource);
}

function decodeListener(value: unknown): ServiceListener {
  const row = record(value);
  return { id: id(row["id"]), label: text(row["label"], 100) };
}

export function decodeItem(value: unknown): ServiceItem {
  const row = record(value);
  return {
    id: id(row["id"]),
    source: id(row["source"], true),
    kind: text(row["kind"], 20, SERVICE_KINDS),
    title: text(row["title"], 500),
    authors: list(row["authors"], 20, (v) => text(v, 200)),
    narrators: list(row["narrators"], 20, (v) => text(v, 200)),
    added_at: integer(row["added_at"]),
    series: text(row["series"], 200),
    seconds: integer(row["seconds"]),
    approximate: flag(row["approximate"]),
    available: flag(row["available"]),
    reason: text(row["reason"], 200),
    cover_url: picture(row["cover_url"]),
    listeners: list(row["listeners"], 50, decodeListener),
    layouts: list(row["layouts"], 2, (v) => text(v, 20, SERVICE_LAYOUTS)),
    parts: integer(row["parts"], 100000),
    files: flag(row["files"]),
  };
}

export function decodeItems(value: unknown): ServiceItems {
  const row = record(value);
  return {
    items: list(row["items"], 2000, decodeItem),
    truncated: flag(row["truncated"]),
    max: integer(row["max"], 100000),
  };
}

export function decodeItemDetail(value: unknown): ServiceItemDetail {
  const row = record(value);
  return {
    item: decodeItem(row["item"]),
    description: text(row["description"], 8000),
    parts: list(row["parts"], 2000, (v): ServiceItemPart => {
      const part = record(v);
      return {
        number: integer(part["number"], 100000),
        title: text(part["title"], 500),
        seconds: integer(part["seconds"]),
      };
    }),
  };
}

// decodeStreams reads the one answer that carries stream addresses. Each must be an http or
// https address, as a typed one must be.
export function decodeStreams(value: unknown): ServiceStream[] {
  return list(record(value)["streams"], 2000, (v): ServiceStream => {
    const row = record(v),
      url = text(row["url"], 2048);
    if (!/^https?:\/\/[^\s]+$/.test(url)) throw new Error("invalid_response");
    return {
      title: text(row["title"], 500),
      url,
      format: text(row["format"], 3, ["", "mp3", "aac"]),
    };
  });
}

// call keeps the server's error code so the page can say what went wrong.
const call = dashboardJSON((code) => new ServiceError(code));

export async function getServices(): Promise<ServiceList> {
  return decodeServiceList(await call("/api/v1/services", "GET"));
}
export async function connectService(input: ServiceInput): Promise<ServiceConnection> {
  return decodeConnection(await call("/api/v1/services", "POST", input));
}
export async function checkService(service: number): Promise<ServiceConnection> {
  return decodeConnection(await call(`/api/v1/services/${service}/check`, "POST"));
}
export async function removeService(service: number): Promise<void> {
  await call(`/api/v1/services/${service}`, "DELETE");
}
export async function getSources(service: number): Promise<ServiceSource[]> {
  return decodeSources(await call(`/api/v1/services/${service}/sources`, "GET"));
}

// getItems lists a service's titles, or one source's when the whole list is too long to read.
export async function getItems(service: number, source = ""): Promise<ServiceItems> {
  return decodeItems(
    await call(
      `/api/v1/services/${service}/items${source ? `?source=${encodeURIComponent(source)}` : ""}`,
      "GET",
    ),
  );
}

export async function getItemDetail(service: number, item: string): Promise<ServiceItemDetail> {
  return decodeItemDetail(
    await call(`/api/v1/services/${service}/items/${encodeURIComponent(item)}`, "GET"),
  );
}

// getStreams asks the service for a title's address. An empty listener is sent as none: the
// service then decides who is listening each time a player plays the address.
export async function getStreams(
  service: number,
  item: string,
  listener: string,
  layout: string,
): Promise<ServiceStream[]> {
  return decodeStreams(
    await call(`/api/v1/services/${service}/items/${encodeURIComponent(item)}/streams`, "POST", {
      listener,
      layout,
    }),
  );
}

// Listening reports: the parent's settings for one service, with the listeners the
// service names on its titles to match the household's profiles to.
export function decodeReportSettings(value: unknown): ServiceReportSettings {
  const row = record(value);
  return {
    enabled: flag(row["enabled"]),
    offline: flag(row["offline"]),
    default_listener: id(row["default_listener"], true),
    who: list(row["who"], 64, (v) => {
      const match = record(v);
      return { profile: integer(match["profile"]), listener: id(match["listener"]) };
    }),
  };
}

export function decodeReportsView(value: unknown): ServiceReportsView {
  const row = record(value);
  return {
    settings: decodeReportSettings(row["settings"]),
    listeners: list(row["listeners"], 2000, decodeListener),
    listeners_error: text(row["listeners_error"], 40),
  };
}

export async function getReports(service: number): Promise<ServiceReportsView> {
  return decodeReportsView(await call(`/api/v1/services/${service}/reports`, "GET"));
}

export async function saveReports(
  service: number,
  settings: ServiceReportSettings,
): Promise<ServiceReportSettings> {
  return decodeReportSettings(await call(`/api/v1/services/${service}/reports`, "PUT", settings));
}
