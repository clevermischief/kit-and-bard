import { providerCardID, savedCardRef } from "./card-id";
import { record } from "./api";
import type { Annotation, Annotations, AnnotationSummary, LibraryCard } from "./api/types.gen";

function validNotes(value: string): boolean {
  const characters = [...value];
  return (
    value.length <= 4000 &&
    characters.every((character) => {
      const code = character.codePointAt(0) ?? 0;
      return (
        (code >= 32 && !(code >= 127 && code <= 159) && !(code >= 0xd800 && code <= 0xdfff)) ||
        ["\n", "\r", "\t"].includes(character)
      );
    })
  );
}
export type LibraryCollection = "library" | "pinned" | "archived" | "all";
function visibility(value: unknown): string {
  if (value !== "library" && value !== "archived") throw new Error("invalid_response");
  return value;
}
export function filterLibraryCards(
  cards: LibraryCard[],
  summaries: ReadonlyMap<string, AnnotationSummary>,
  collection: LibraryCollection,
): LibraryCard[] {
  return cards.filter((card) => {
    const entry = summaries.get(card.id),
      location = entry?.visibility ?? "library";
    if (collection === "all") return true;
    if (collection === "pinned") return location === "library" && entry?.pinned === true;
    return location === collection;
  });
}
function revision(value: unknown): number {
  if (typeof value !== "number" || !Number.isSafeInteger(value) || value < 0)
    throw new Error("invalid_response");
  return value;
}
export function decodeAnnotation(value: unknown): Annotation {
  const row = record(value),
    id = providerCardID(row["card_id"]),
    pinned = row["pinned"],
    notes = row["notes"],
    revision = row["revision"];
  if (
    typeof pinned !== "boolean" ||
    typeof notes !== "string" ||
    !validNotes(notes) ||
    typeof revision !== "number" ||
    !Number.isSafeInteger(revision) ||
    revision < 0
  )
    throw new Error("invalid_response");
  return { card_id: id, pinned, notes, revision, visibility: visibility(row["visibility"]) };
}
export function decodeAnnotations(value: unknown): Annotations {
  const row = record(value);
  if (!Array.isArray(row["cards"]) || row["cards"].length > 10000)
    throw new Error("invalid_response");
  const cards = row["cards"].map((item: unknown): AnnotationSummary => {
    const recordValue = record(item),
      id = savedCardRef(recordValue["card_id"]),
      pinned = recordValue["pinned"],
      hasNotes = recordValue["has_notes"];
    if (typeof pinned !== "boolean" || typeof hasNotes !== "boolean")
      throw new Error("invalid_response");
    return {
      card_id: id,
      pinned,
      has_notes: hasNotes,
      visibility: visibility(recordValue["visibility"]),
      revision: revision(recordValue["revision"]),
    };
  });
  if (new Set(cards.map((card) => card.card_id)).size !== cards.length)
    throw new Error("invalid_response");
  return { cards };
}
export async function getAnnotations(signal: AbortSignal): Promise<Annotations> {
  const response = await fetch("/api/v1/library/annotations", {
    signal,
    credentials: "same-origin",
    cache: "no-store",
  });
  if (!response.ok) throw new Error("request_failed");
  const value: unknown = await response.json();
  return decodeAnnotations(value);
}
export async function getAnnotation(id: string, signal: AbortSignal): Promise<Annotation> {
  const response = await fetch(`/api/v1/cards/${providerCardID(id)}/annotation`, {
    signal,
    credentials: "same-origin",
    cache: "no-store",
  });
  if (!response.ok) throw new Error("request_failed");
  const value: unknown = await response.json();
  const result = decodeAnnotation(value);
  if (result.card_id !== id) throw new Error("invalid_response");
  return result;
}
export async function saveAnnotation(value: Annotation, signal: AbortSignal): Promise<Annotation> {
  const valid = decodeAnnotation(value);
  const response = await fetch(`/api/v1/cards/${valid.card_id}/annotation`, {
    method: "PUT",
    signal,
    credentials: "same-origin",
    cache: "no-store",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      visibility: valid.visibility,
      pinned: valid.pinned,
      notes: valid.notes,
      revision: valid.revision,
    }),
  });
  if (!response.ok) throw new Error(response.status === 409 ? "conflict" : "request_failed");
  const body: unknown = await response.json(),
    result = decodeAnnotation(body);
  if (
    result.card_id !== valid.card_id ||
    result.revision !== valid.revision + 1 ||
    result.visibility !== valid.visibility ||
    result.pinned !== valid.pinned ||
    result.notes !== valid.notes
  )
    throw new Error("invalid_response");
  return result;
}

export async function saveVisibility(
  value: string,
  cards: { card_id: string; revision: number }[],
  signal: AbortSignal,
): Promise<Annotations> {
  if (
    !cards.length ||
    cards.length > 500 ||
    new Set(cards.map((card) => card.card_id)).size !== cards.length
  )
    throw new Error("invalid_request");
  const body = {
    visibility: visibility(value),
    cards: cards.map((card) => ({
      card_id: providerCardID(card.card_id),
      revision: revision(card.revision),
    })),
  };
  const response = await fetch("/api/v1/library/visibility", {
    method: "PUT",
    signal,
    credentials: "same-origin",
    cache: "no-store",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  if (!response.ok) throw new Error(response.status === 409 ? "conflict" : "request_failed");
  const data: unknown = await response.json(),
    result = decodeAnnotations(data);
  const expected = new Map(cards.map((card) => [card.card_id, card.revision + 1]));
  if (
    result.cards.length !== cards.length ||
    result.cards.some(
      (card) => card.visibility !== value || card.revision !== expected.get(card.card_id),
    )
  )
    throw new Error("invalid_response");
  return result;
}
