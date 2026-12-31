import type { LibraryCard } from "../api/types.gen";
import { distance } from "./match";
import { cropKey, type ScanRow } from "./review";
import type { LiveFace } from "./sweep";

// Live observations share the still draft. Unresolved faces stay editable in
// review for manual search or NFC tap identification.
export function liveReview(
  cards: () => LibraryCard[],
  rows: () => ScanRow[],
  nextKey: () => number,
  onFull: () => void,
) {
  const signatures = new Map<number, Float32Array>();
  const identities = new Map<string, number>();
  const edited = new Set<number>();
  const automatic = new Map<number, { title: string; author: string }>();
  function owned(row: ScanRow) {
    const snapshot = automatic.get(row.key);
    return (
      !edited.has(row.key) &&
      !row.cardID &&
      row.title === (snapshot?.title ?? "") &&
      row.author === (snapshot?.author ?? "")
    );
  }
  function locate(observation: LiveFace, id: string, previousKey?: number) {
    const list = rows();
    const known = id
      ? (identities.get(id) ?? list.find((r) => r.cardID === id || r.suggestion === id)?.key)
      : undefined;
    const key =
      known ??
      previousKey ??
      [...signatures].find(([key, sample]) => {
        const match = list.find((r) => r.key === key);
        if (id && match?.suggestion && match.suggestion !== id) return false;
        return distance(sample, observation.sample) < 0.12;
      })?.[0];
    return { key, known, row: list.find((r) => r.key === key) };
  }
  function save(observation: LiveFace, id: string, previousKey?: number) {
    const found = locate(observation, id, previousKey);
    if (found.key !== undefined && !found.row) return;
    if (found.known !== undefined && found.row) {
      const provisional = rows().find((r) => r.key === previousKey && r.key !== found.known);
      if (provisional && owned(provisional)) rows().splice(rows().indexOf(provisional), 1);
      if (!found.row.crop) storeCrop(rows(), observation, nextKey, onFull, found.row);
      return found.row.key;
    }
    const row = storeCrop(rows(), observation, nextKey, onFull, found.row);
    if (!row) return;
    signatures.set(row.key, observation.sample);
    if (id) {
      const card = cards().find((c) => c.id === id);
      if (card && owned(row)) {
        row.suggestion = id;
        row.title = card.title;
        row.author = card.author;
        automatic.set(row.key, { title: row.title, author: row.author });
      }
      identities.set(id, row.key);
    }
    return row.key;
  }
  return { save, edited: (key: number) => edited.add(key) };
}

function storeCrop(
  list: ScanRow[],
  observation: LiveFace,
  nextKey: () => number,
  onFull: () => void,
  row?: ScanRow,
) {
  if (!row && list.length >= 500) {
    onFull();
    return;
  }
  const crop = observation.face.toDataURL("image/jpeg", 0.88);
  if (
    list.reduce((sum, r) => sum + r.crop.length, crop.length - (row?.crop.length ?? 0)) >
    24 * 1024 * 1024
  ) {
    onFull();
    return;
  }
  if (!row) {
    const newKey = nextKey();
    list.push({
      key: newKey,
      crop,
      fingerprint: cropKey(crop),
      title: "",
      author: "",
      cardID: "",
      suggestion: "",
      quantity: 1,
      product: "",
      alternatives: observation.box.candidates ?? [],
    });
    row = list[list.length - 1];
    if (!row) return;
  } else {
    row.crop = crop;
    row.fingerprint = cropKey(crop);
  }
  return row;
}
