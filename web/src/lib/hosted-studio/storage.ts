// Browser-local IndexedDB + OPFS persistence for studio.kitandbard.com.
// Commit structured records and originals in one IndexedDB transaction.
// Schema versioned for future portable .kbcard.zip export/import.

export const STUDIO_STORE_DB = "kb-hosted-studio-v1";
export const STUDIO_STORE_SCHEMA = 1;
const BLOB_DIR = "kb-studio-blobs";
const STORES = ["records", "blobs"] as const;

export interface StoredBlob {
  bytes: Uint8Array;
  contentType: string;
}

function openDB(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    const req = indexedDB.open(STUDIO_STORE_DB, STUDIO_STORE_SCHEMA);
    req.onupgradeneeded = () => {
      const db = req.result;
      for (const name of STORES) {
        if (!db.objectStoreNames.contains(name)) db.createObjectStore(name);
      }
    };
    req.onsuccess = () => resolve(req.result);
    req.onblocked = () => reject(new Error("storage_blocked"));
    req.onerror = () => reject(req.error ?? new Error("idb_open_failed"));
  });
}

async function read<T>(name: "records" | "blobs", key: string): Promise<T | undefined> {
  const db = await openDB();
  try {
    return await new Promise<T | undefined>((resolve, reject) => {
      const tx = db.transaction(name);
      const req = tx.objectStore(name).get(key);
      tx.oncomplete = () => resolve(req.result as T | undefined);
      tx.onabort = () => reject(tx.error);
    });
  } finally {
    db.close();
  }
}

async function commit(change: (tx: IDBTransaction) => void): Promise<void> {
  const db = await openDB();
  try {
    await new Promise<void>((resolve, reject) => {
      const tx = db.transaction(["records", "blobs"], "readwrite");
      tx.oncomplete = () => resolve();
      tx.onabort = () => reject(tx.error);
      try {
        change(tx);
      } catch (error) {
        tx.abort();
        reject(error);
      }
    });
  } finally {
    db.close();
  }
}

// Read pre-upgrade OPFS files once. Copy bytes and remove metadata atomically.
// A failed migration leaves the old original recoverable and blocks the editor.
async function legacyFiles(db: IDBDatabase): Promise<string[]> {
  return new Promise((resolve, reject) => {
    const tx = db.transaction("records");
    const req = tx.objectStore("records").getAllKeys();
    tx.oncomplete = () => resolve(req.result.map(String).filter((k) => k.startsWith("blobmeta:")));
    tx.onabort = () => reject(tx.error);
  });
}
async function migrateLegacy(): Promise<void> {
  const db = await openDB();
  const keys = await legacyFiles(db).finally(() => db.close());
  if (!keys.length) return;
  const dir = await (await navigator.storage.getDirectory()).getDirectoryHandle(BLOB_DIR);
  for (const label of keys) {
    const key = label.slice(9);
    const name = key.replace(/[^a-zA-Z0-9._-]/g, "_");
    const file = await (await dir.getFileHandle(name)).getFile();
    const bytes = new Uint8Array(await file.arrayBuffer());
    const contentType = await read<string>("records", label);
    await commit((tx) => {
      tx.objectStore("blobs").put({ bytes, contentType }, key);
      tx.objectStore("records").delete(label);
    });
    await dir.removeEntry(name);
  }
}

export class StudioLocalStore {
  // The memory implementation is used only by the Node contract tests.
  readonly #memory =
    typeof indexedDB === "undefined" &&
    typeof window === "undefined" &&
    typeof self === "undefined";
  readonly #records = new Map<string, unknown>();
  readonly #blobs = new Map<string, StoredBlob>();
  readonly #pending = new Map<string, StoredBlob | null>();

  #workspace = "";
  async ready() {
    if (this.#memory) return;
    await navigator.locks.request(STUDIO_STORE_DB, async () => {
      await migrateLegacy();
      this.#workspace = (await read<string>("records", "workspace")) ?? crypto.randomUUID();
      await commit((tx) => tx.objectStore("records").put(this.#workspace, "workspace"));
    });
  }

  async exclusive<T>(work: () => Promise<T>): Promise<T> {
    const run = async () => {
      try {
        // Old tabs must never mutate a workspace recreated after clearing or importing.
        if (
          !this.#memory &&
          (!this.#workspace || (await read("records", "workspace")) !== this.#workspace)
        )
          throw new Error("workspace_changed");
        return await work();
      } finally {
        this.#pending.clear();
      }
    };
    if (this.#memory) return run();
    return navigator.locks.request(STUDIO_STORE_DB, run);
  }

  async getJSON<T>(key: string): Promise<T | undefined> {
    if (this.#memory) return structuredClone(this.#records.get(key)) as T | undefined;
    return read<T>("records", key);
  }

  async putJSON(key: string, value: unknown, restored = false): Promise<void> {
    if (this.#memory) {
      this.#records.set(key, structuredClone(value));
      for (const [id, item] of this.#pending) {
        if (item) this.#blobs.set(id, item);
        else this.#blobs.delete(id);
      }
    } else {
      await commit((tx) => {
        tx.objectStore("records").put(value, key);
        if (restored) tx.objectStore("records").put(crypto.randomUUID(), "workspace");
        const files = tx.objectStore("blobs");
        for (const [id, item] of this.#pending) {
          if (item) files.put(item, id);
          else files.delete(id);
        }
      });
    }
    this.#pending.clear();
  }

  putBlob(key: string, bytes: Uint8Array, contentType: string) {
    this.#pending.set(key, { bytes, contentType });
  }

  async getBlob(key: string): Promise<StoredBlob | undefined> {
    if (this.#memory) return this.#blobs.get(key);
    return read<StoredBlob>("blobs", key);
  }

  deleteBlob(key: string) {
    this.#pending.set(key, null);
  }

  async keys(): Promise<string[]> {
    const db = await openDB();
    try {
      return await new Promise<string[]>((resolve, reject) => {
        const tx = db.transaction("blobs");
        const req = tx.objectStore("blobs").getAllKeys();
        tx.oncomplete = () => resolve(req.result.map(String));
        tx.onabort = () => reject(tx.error);
      });
    } finally {
      db.close();
    }
  }

  async clear(): Promise<void> {
    if (navigator.storage?.getDirectory) {
      const dir = await navigator.storage.getDirectory();
      try {
        await dir.removeEntry(BLOB_DIR, { recursive: true });
      } catch (error) {
        if (!(error instanceof DOMException && error.name === "NotFoundError")) throw error;
      }
    }
    await commit((tx) => {
      tx.objectStore("records").clear();
      tx.objectStore("blobs").clear();
    });
  }
}

export async function sha256Hex(bytes: Uint8Array): Promise<string> {
  const digest = await crypto.subtle.digest("SHA-256", bytes as unknown as BufferSource);
  return Array.from(new Uint8Array(digest), (b) => b.toString(16).padStart(2, "0")).join("");
}

export function decodeBase64(b64: string): Uint8Array {
  const raw = atob(b64);
  const out = new Uint8Array(raw.length);
  for (let i = 0; i < raw.length; i++) out[i] = raw.charCodeAt(i);
  return out;
}
