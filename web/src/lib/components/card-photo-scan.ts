import type { LibraryCard } from "../api/types.gen";
import { canvas, cropPhoto, hasPrintedDetail, type Crop } from "../card-scan/photo";
import { cropKey, type ScanRow } from "../card-scan/review";
import { scanIndex, type IndexProgress } from "../card-scan/scan-index";
import { readFace } from "../card-scan/scan-read";
import { shortEdge, suggestedShortEdge } from "../card-scan/still-size";

export const MAX_SCAN_ROWS = 500;
export const CROP_BUDGET_BYTES = 24 * 1024 * 1024;

export type ScanIndexHandle = ReturnType<typeof scanIndex>;

export function hasLiveCamera(): boolean {
  return typeof navigator !== "undefined" && !!navigator.mediaDevices && globalThis.isSecureContext;
}

export function frontPreviewUrl(image: ImageData): string {
  const ctx = canvas(image.width, image.height);
  ctx.putImageData(image, 0, 0);
  return ctx.canvas.toDataURL("image/jpeg", 0.7);
}

export interface PrepareIndexInput {
  cards: readonly LibraryCard[];
  held: ReadonlySet<string>;
  onProgress: (next: IndexProgress) => void;
  onFront: (url: string) => void;
}

export function createScanIndex(input: PrepareIndexInput): ScanIndexHandle {
  const { cards, held, onProgress, onFront } = input;
  const eligible = new Set(
    cards.filter((card) => !held.has(card.id)).map((card) => card.cover_url),
  );
  let frontCount = 0;
  return scanIndex(
    cards,
    (next) => {
      onProgress(next);
    },
    (key, image) => {
      if (frontCount >= 3 || !eligible.has(key)) return;
      frontCount++;
      onFront(frontPreviewUrl(image));
    },
  );
}

export async function searchStillPhoto(
  index: ScanIndexHandle | undefined,
  photo: HTMLCanvasElement,
): Promise<Crop[]> {
  const found = await index?.findAll(photo);
  return found?.faces ?? [];
}

// A crop the parent drew is searched on its own, so the picture is still checked before the text.
export async function findWithinFace(
  index: ScanIndexHandle | undefined,
  face: HTMLCanvasElement,
): Promise<Pick<Crop, "verifiedID" | "candidates">> {
  const found = (await index?.find(face)) ?? [];
  return found.find((f) => f.verifiedID) ?? found.find((f) => f.candidates) ?? {};
}

export function addTapRow(
  rows: ScanRow[],
  ignored: ReadonlySet<string>,
  card: LibraryCard,
  nextKey: () => number,
): "added" | "duplicate" | "dismissed" | "full" {
  if (ignored.has("card:" + card.id)) return "dismissed";
  if (rows.some((row) => (row.cardID || row.suggestion) === card.id)) return "duplicate";
  if (rows.length >= MAX_SCAN_ROWS) return "full";
  rows.push({
    key: nextKey(),
    cardID: card.id,
    suggestion: "",
    crop: "",
    fingerprint: "card:" + card.id,
    title: card.title,
    author: card.author,
    quantity: 1,
    alternatives: [],
    product: "",
  });
  return "added";
}

function findMatchingRow(
  rows: readonly ScanRow[],
  fingerprint: string,
  suggestion: string,
): ScanRow | undefined {
  return rows.find(
    (r) =>
      r.fingerprint === fingerprint ||
      (suggestion !== "" && (r.cardID === suggestion || r.suggestion === suggestion)),
  );
}

export interface AddFaceInput {
  rows: ScanRow[];
  cards: readonly LibraryCard[];
  ignored: ReadonlySet<string>;
  face: HTMLCanvasElement;
  found: Pick<Crop, "verifiedID" | "candidates">;
  wholePhoto: boolean;
  nextKey: () => number;
}

export function addFaceRow(input: AddFaceInput): { key?: number; budgetFull: boolean } {
  const { rows, cards, ignored, face, found, wholePhoto, nextKey } = input;
  const result = readFace(found, cards);
  if (wholePhoto && !result.suggestion && !result.alternatives.length) return { budgetFull: false };
  const image = face.toDataURL("image/jpeg", 0.9);
  const fingerprint = cropKey(image);
  if (ignored.has(fingerprint)) return { budgetFull: false };
  if (result.suggestion && ignored.has("card:" + result.suggestion)) return { budgetFull: false };
  const retainedBytes = rows.reduce((total, row) => total + row.crop.length, 0);
  const existing = findMatchingRow(rows, fingerprint, result.suggestion);
  if (existing) {
    if (!existing.crop && retainedBytes + image.length <= CROP_BUDGET_BYTES) {
      existing.crop = image;
      existing.fingerprint = fingerprint;
    }
    return { key: existing.key, budgetFull: false };
  }
  if (retainedBytes + image.length > CROP_BUDGET_BYTES) return { budgetFull: true };
  const key = nextKey();
  rows.push({
    key,
    crop: image,
    fingerprint,
    title: result.title,
    author: result.author,
    cardID: "",
    suggestion: result.suggestion,
    quantity: 1,
    product: "",
    alternatives: result.alternatives,
  });
  return { key, budgetFull: false };
}

export interface ProcessRegionsInput {
  source: HTMLCanvasElement;
  crops: readonly Crop[];
  wholePhoto: boolean;
  manual: boolean;
  signal: AbortSignal;
  index: ScanIndexHandle | undefined;
  rows: ScanRow[];
  cards: readonly LibraryCard[];
  ignored: ReadonlySet<string>;
  smallRows: Set<number>;
  nextKey: () => number;
}

function shouldSkipCrop(crop: Crop, face: HTMLCanvasElement, manual: boolean): boolean {
  return !manual && !crop.verifiedID && !crop.candidates && !hasPrintedDetail(face);
}

export async function processStillRegions(input: ProcessRegionsInput): Promise<boolean> {
  const { source, crops, wholePhoto, manual, signal, index, rows, cards, ignored, smallRows } =
    input;
  let budgetFull = false;
  for (const crop of crops) {
    if (signal.aborted || budgetFull || rows.length >= MAX_SCAN_ROWS) break;
    const face = cropPhoto(source, crop);
    if (shouldSkipCrop(crop, face, manual)) continue;
    const found = manual ? await findWithinFace(index, face) : crop;
    if (signal.aborted) break;
    const added = addFaceRow({
      rows,
      cards,
      ignored,
      face,
      found,
      wholePhoto,
      nextKey: input.nextKey,
    });
    if (added.budgetFull) budgetFull = true;
    if (added.key && !wholePhoto && shortEdge(crop, source) < suggestedShortEdge) {
      smallRows.add(added.key);
    }
  }
  return budgetFull;
}

export function pickRowCard(
  rows: ScanRow[],
  row: ScanRow,
  cards: readonly LibraryCard[],
  id: string,
): ScanRow[] {
  const card = cards.find((c) => c.id === id);
  const dup =
    card &&
    rows.find((other) => other.key !== row.key && (other.cardID === id || other.suggestion === id));
  if (dup && card) {
    if (!dup.crop && row.crop) {
      dup.crop = row.crop;
      dup.fingerprint = row.fingerprint;
    }
    dup.cardID = card.id;
    dup.suggestion = "";
    dup.title = card.title;
    dup.author = card.author;
    return rows.filter((other) => other.key !== row.key);
  }
  row.cardID = card?.id ?? "";
  row.suggestion = "";
  if (card) {
    row.title = card.title;
    row.author = card.author;
  }
  return rows;
}

export function removeScanRow(rows: ScanRow[], ignored: Set<string>, row: ScanRow): ScanRow[] {
  ignored.add(row.fingerprint);
  if (row.cardID || row.suggestion) ignored.add("card:" + (row.cardID || row.suggestion));
  return rows.filter((other) => other.key !== row.key);
}

export function summarizeScanRows(
  rows: readonly ScanRow[],
  cards: readonly LibraryCard[],
  held: ReadonlySet<string>,
  alreadySelected: ReadonlySet<string>,
): { selection: string[]; embargoed: number; overLimit: boolean } {
  const usable = (id: string) => !held.has(id) && cards.some((c) => c.id === id);
  const picked = [...new Set(rows.map((row) => row.cardID).filter(usable))];
  const selection = [...new Set([...picked, ...rows.map((row) => row.suggestion).filter(usable)])];
  const embargoed = new Set(
    rows.flatMap((row) => [row.cardID, row.suggestion]).filter((id) => held.has(id)),
  ).size;
  const overLimit = new Set([...alreadySelected, ...selection]).size > MAX_SCAN_ROWS;
  return { selection, embargoed, overLimit };
}
