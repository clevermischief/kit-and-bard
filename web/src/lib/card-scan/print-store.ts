import type { Anchors } from "./keypoints";

// Cover fingerprints kept on this device, so the matching index is ready without
// reading every cover again. Entries are keyed by the cover's own address, which
// changes when the artwork does. Bump FINGERPRINT when the stored data changes
// shape or meaning; older entries are then rebuilt.
export const FINGERPRINT = 3;
const DATABASE = "kb-card-scan",
  STORE = "covers",
  META = "meta",
  WEIGHTS_KEY = "lookalike-weights";

export interface StoredCover {
  key: string;
  version: number;
  width: number;
  height: number;
  bits: Uint32Array;
  x: Uint16Array;
  y: Uint16Array;
  angle: Int16Array;
  unit: Uint8Array;
  grid: Uint8Array;
}

// Positions to 1/64 pixel, angles to 1/10000 radian, sizes to 1/100: about 39
// bytes a point where plain floats would take 48.
export function pack(key: string, anchors: Anchors, grid: Int16Array): StoredCover {
  return {
    key,
    version: FINGERPRINT,
    width: anchors.width,
    height: anchors.height,
    bits: anchors.bits,
    x: Uint16Array.from(anchors.x, (v) => Math.round(v * 64)),
    y: Uint16Array.from(anchors.y, (v) => Math.round(v * 64)),
    angle: Int16Array.from(anchors.angle, (v) => Math.round(v * 10000)),
    unit: Uint8Array.from(anchors.unit, (v) => Math.min(255, Math.round(v * 100))),
    grid: Uint8Array.from(grid, (v) => Math.max(0, v)),
  };
}

export function unpack(stored: StoredCover): { anchors: Anchors; grid: Int16Array } | null {
  const points = stored.x?.length ?? 0;
  if (stored.version !== FINGERPRINT || !points || stored.bits?.length !== points * 8) return null;
  if (
    stored.y?.length !== points ||
    stored.angle?.length !== points ||
    stored.unit?.length !== points ||
    !stored.grid?.length
  )
    return null;
  return {
    anchors: {
      bits: stored.bits,
      x: Float32Array.from(stored.x, (v) => v / 64),
      y: Float32Array.from(stored.y, (v) => v / 64),
      angle: Float32Array.from(stored.angle, (v) => v / 10000),
      unit: Float32Array.from(stored.unit, (v) => v / 100),
      width: stored.width,
      height: stored.height,
    },
    grid: Int16Array.from(stored.grid),
  };
}

function settle<T>(request: IDBRequest<T>) {
  return new Promise<T>((resolve, reject) => {
    request.onsuccess = () => resolve(request.result);
    request.onerror = () => reject(request.error ?? new Error("scan_store"));
  });
}

interface StoredWeights {
  version: number;
  signature: string;
  flat: Float32Array;
  count: number;
  tiles: number;
}

function done(tx: IDBTransaction) {
  return new Promise<void>((resolve) => {
    tx.oncomplete = tx.onerror = tx.onabort = () => resolve();
  });
}

async function readStoredWeights(
  db: IDBDatabase | null,
  signature: string,
): Promise<Float32Array[] | null> {
  if (!db) return null;
  try {
    const raw = await settle<StoredWeights | undefined>(
      db.transaction(META).objectStore(META).get(WEIGHTS_KEY),
    );
    if (
      !raw ||
      raw.version !== FINGERPRINT ||
      raw.signature !== signature ||
      raw.flat.length !== raw.count * raw.tiles
    )
      return null;
    return Array.from({ length: raw.count }, (_, i) =>
      raw.flat.slice(i * raw.tiles, (i + 1) * raw.tiles),
    );
  } catch {
    return null;
  }
}

async function writeStoredWeights(
  db: IDBDatabase | null,
  signature: string,
  weights: readonly Float32Array[],
) {
  if (!db || !weights.length) return;
  const tiles = weights[0]?.length ?? 0;
  const flat = new Float32Array(weights.length * tiles);
  weights.forEach((w, i) => flat.set(w, i * tiles));
  try {
    const tx = db.transaction(META, "readwrite");
    tx.objectStore(META).put(
      { version: FINGERPRINT, signature, flat, count: weights.length, tiles },
      WEIGHTS_KEY,
    );
    await done(tx);
  } catch {
    /* Weights will be recomputed on next open. */
  }
}

// A private window or a full disk leaves the scanner working without the store.
export async function openStore() {
  let db: IDBDatabase | null = null;
  try {
    const opening = indexedDB.open(DATABASE, 2);
    opening.onupgradeneeded = () => {
      const target = opening.result;
      if (!target.objectStoreNames.contains(STORE))
        target.createObjectStore(STORE, { keyPath: "key" });
      if (!target.objectStoreNames.contains(META)) target.createObjectStore(META);
    };
    db = await settle(opening);
  } catch {
    db = null;
  }
  return {
    async read(keys: string[]) {
      const found = new Map<string, StoredCover>();
      if (!db || !keys.length) return found;
      const wanted = new Set(keys);
      try {
        const all = await settle<StoredCover[]>(db.transaction(STORE).objectStore(STORE).getAll());
        for (const record of all)
          if (record && wanted.has(record.key)) found.set(record.key, record);
      } catch {
        found.clear();
      }
      return found;
    },
    async write(cover: StoredCover) {
      if (!db) return;
      try {
        const tx = db.transaction(STORE, "readwrite");
        tx.objectStore(STORE).put(cover);
        await done(tx);
      } catch {
        /* The cover stays in this session's index; it is described again next time. */
      }
    },
    readWeights: (signature: string) => readStoredWeights(db, signature),
    writeWeights: (signature: string, weights: readonly Float32Array[]) =>
      writeStoredWeights(db, signature, weights),
    // Forget covers that are no longer in the household's visible library.
    async keepOnly(keys: ReadonlySet<string>) {
      if (!db) return;
      try {
        const tx = db.transaction(STORE, "readwrite"),
          store = tx.objectStore(STORE);
        for (const key of await settle(store.getAllKeys()))
          if (typeof key === "string" && !keys.has(key)) store.delete(key);
        await done(tx);
      } catch {
        /* Stale entries are harmless: the index is always built from the current library. */
      }
    },
  };
}

// Remove every stored fingerprint, for sign-out or a change of household.
export function forgetCovers() {
  return new Promise<void>((resolve) => {
    try {
      const request = indexedDB.deleteDatabase(DATABASE);
      request.onsuccess = request.onerror = request.onblocked = () => resolve();
    } catch {
      resolve();
    }
  });
}
