import { record, request } from "./api";
import type { ArtworkStatus, LibraryCard } from "./api/types.gen";

/** The library keeps the digital cover separately when a photographed front takes its place. */
export function digitalCoverURL(
  card: Pick<LibraryCard, "digital_cover_url" | "cover_url" | "photo_url">,
): string {
  return card.digital_cover_url || (card.cover_url !== card.photo_url ? card.cover_url : "");
}

export function isPhotoURL(value: string): boolean {
  return /^\/api\/v1\/card-photos\/[a-f0-9]{64}$/.test(value);
}

// A cached original, or a cover's tile: the smaller copy the dashboard shows.
export function isLocalArtwork(value: string): boolean {
  return /^\/api\/v1\/artwork\/[a-f0-9]{64}(\/tile1)?$/.test(value);
}

export async function getArtworkStatus(): Promise<ArtworkStatus> {
  const row = record(await request("/api/v1/artwork/status"));
  if (typeof row["indexing"] !== "boolean") throw new Error("invalid_response");
  const count = (key: string) => {
    const value = row[key];
    if (typeof value !== "number" || !Number.isSafeInteger(value) || value < 0)
      throw new Error("invalid_response");
    return value;
  };
  return {
    indexing: row["indexing"],
    registered: count("registered"),
    ready: count("ready"),
    failed: count("failed"),
    bytes: count("bytes"),
    cards_done: count("cards_done"),
    cards_total: count("cards_total"),
    cards_failed: count("cards_failed"),
  };
}
