import { providerCardID } from "./card-id";
import { record } from "./api";
import type {
  RelatedCard,
  RelationshipRequest,
  RelationshipView,
  SeriesSetting,
  LibraryCard,
} from "./api/types.gen";

function text(row: Record<string, unknown>, key: string, max = 2048): string {
  const value = row[key];
  if (typeof value !== "string" || value.length > max) throw new Error("invalid_response");
  return value;
}
function position(value: unknown): number | null {
  if (value === null) return null;
  if (typeof value !== "number" || !Number.isSafeInteger(value) || value < 1 || value > 10000)
    throw new Error("invalid_response");
  return value;
}
function setting(value: unknown): SeriesSetting {
  const row = record(value),
    mode = text(row, "mode", 16),
    title = text(row, "title", 512),
    order = position(row["position"]);
  if (
    !["provider", "local", "none"].includes(mode) ||
    (mode === "local" ? !title.trim() : title !== "" || order !== null)
  )
    throw new Error("invalid_response");
  return { mode, title, position: order };
}
function card(value: unknown): RelatedCard {
  const row = record(value),
    kind = text(row, "kind", 16),
    title = text(row, "title", 512);
  if (
    !["official", "myo", "other"].includes(kind) ||
    !title.trim() ||
    typeof row["archived"] !== "boolean"
  )
    throw new Error("invalid_response");
  return {
    id: providerCardID(text(row, "id", 32)),
    title,
    kind,
    archived: row["archived"],
    position: position(row["position"]),
  };
}
function cards(row: Record<string, unknown>, key: string, max: number): RelatedCard[] {
  const values = row[key];
  if (!Array.isArray(values) || values.length > max) throw new Error("invalid_response");
  const result = values.map(card);
  if (new Set(result.map((c) => c.id)).size !== result.length) throw new Error("invalid_response");
  return result;
}
export function decodeRelationships(value: unknown, cardID: string): RelationshipView {
  const row = record(value),
    revision = row["revision"];
  if (
    text(row, "card_id", 32) !== cardID ||
    typeof revision !== "number" ||
    !Number.isSafeInteger(revision) ||
    revision < 0
  )
    throw new Error("invalid_response");
  return {
    card_id: providerCardID(cardID),
    revision,
    setting: setting(row["setting"]),
    series_title: text(row, "series_title"),
    position: position(row["position"]),
    versions: cards(row, "versions", 100),
    suggestions: cards(row, "suggestions", 20),
    series: cards(row, "series", 10000),
    previous: cards(row, "previous", 10000),
    next: cards(row, "next", 10000),
  };
}
export async function relationshipRequest(
  cardID: string,
  signal: AbortSignal,
  change?: RelationshipRequest,
): Promise<RelationshipView> {
  const options: RequestInit = { signal, credentials: "same-origin", cache: "no-store" };
  if (change) {
    options.method = "PUT";
    options.headers = { "Content-Type": "application/json" };
    options.body = JSON.stringify(change);
  }
  const response = await fetch(
    `/api/v1/cards/${encodeURIComponent(cardID)}/relationships`,
    options,
  );
  if (!response.ok)
    throw new Error(response.status === 409 ? "conflict" : "relationships_unavailable");
  const value: unknown = await response.json();
  return decodeRelationships(value, cardID);
}
export function relatedInspectorCard(value: RelatedCard): LibraryCard {
  return {
    id: value.id,
    title: value.title,
    kind: value.kind,
    author: "",
    series: "",
    description: "",
    cover_url: "",
    duration: null,
    added_at: null,
    changed_at: null,
    played_at: null,
  };
}
