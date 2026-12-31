// The uploads of one open draft. Files go one at a time straight to Yoto's presigned
// URL, with the screen kept awake while they do; once a file is sent the server waits
// for the transcode, and the page only asks how it stands until the reference arrives.
import { SvelteSet } from "svelte/reactivity";
import type { Item } from "./api/types.gen";
import { BuilderError, getUpload, putFile, sendUpload, uploadSlot } from "./builder";
import type { Picked } from "./picked";
import { keepFile } from "./studio-media";

const POLL_DELAY = 2000;

// UploadRow is what the queue needs of a draft row.
export interface UploadRow {
  key: number;
  item: Item;
  progress: number | null; // upload fraction while the file is being sent
  failure: string; // why the last upload or transcode failed
  file?: Picked; // kept only while this page is open, to retry
  stem?: string; // the title shown before the server tidied it
}

// UploadHost is the draft the queue works for.
export interface UploadHost {
  rows(): UploadRow[];
  changed(): void;
  loudnorm(): boolean;
}

export class UploadQueue {
  uploading = $state(false);
  #polls = new SvelteSet<string>(); // uploads being followed
  #wake: WakeLockSentinel | null = null;
  #closed = false;

  constructor(readonly host: UploadHost) {}

  #find(key: number): UploadRow | undefined {
    return this.host.rows().find((row) => row.key === key);
  }

  #loudnormFor(key: number): boolean {
    return this.#find(key)?.item.loudnorm ?? this.host.loudnorm();
  }

  // pump sends waiting files one at a time, keeping the screen awake while it does.
  async pump(): Promise<void> {
    if (this.uploading) return;
    this.uploading = true;
    try {
      for (;;) {
        const next = this.host
          .rows()
          .find(
            (row) =>
              row.file &&
              !row.item.upload &&
              !row.item.audio &&
              !row.failure &&
              row.progress === null,
          );
        if (!next || this.#closed) break;
        await this.#wakeLock();
        await this.#send(next.key);
      }
    } finally {
      this.uploading = false;
      void this.#wake?.release().catch(() => {});
      this.#wake = null;
    }
  }

  // retry sends a failed file again, or asks again about a failed transcode.
  retry(key: number): void {
    const row = this.#find(key);
    if (!row) return;
    row.failure = "";
    if (row.item.upload) this.follow(key, row.item.upload, row.item.title);
    else void this.pump();
  }

  async #send(key: number): Promise<void> {
    const start = this.#find(key);
    if (!start?.file) return;
    const file = start.file;
    start.progress = 0;
    try {
      const blob = await file.open();
      const slot = await uploadSlot();
      await putFile(slot.url, blob, file.type, (fraction) => {
        const row = this.#find(key);
        if (row) row.progress = fraction;
      });
      void keepFile(blob, "audio", file.name); // kept for later, when Studio files are on
      const sent = await sendUpload(slot.id, file.name, this.#loudnormFor(key));
      const row = this.#find(key);
      if (!row) return;
      row.item.upload = slot.id;
      if (row.item.title === row.stem && sent.title) row.item.title = sent.title;
      this.host.changed();
      this.follow(key, slot.id, file.name);
    } catch (e) {
      const row = this.#find(key);
      if (row) row.failure = e instanceof BuilderError ? e.code : "upload_failed";
    } finally {
      const row = this.#find(key);
      if (row) row.progress = null;
    }
  }

  // follow asks how a sent upload stands until Yoto has transcoded it. After a server
  // restart the upload is unknown, so it is sent again.
  follow(key: number, upload: string, filename: string): void {
    if (this.#polls.has(upload)) return;
    this.#polls.add(upload);
    const tick = async (): Promise<void> => {
      if (this.#closed) return;
      try {
        const state = await getUpload(upload).catch(async (e) => {
          if (e instanceof BuilderError && e.code === "upload_unknown")
            return sendUpload(upload, filename, this.#loudnormFor(key));
          throw e;
        });
        const row = this.#find(key);
        if (!row || row.item.upload !== upload) {
          this.#polls.delete(upload);
          return;
        }
        if (state.state === "ready" && state.audio) {
          row.item.audio = state.audio;
          delete row.item.upload;
          delete row.file;
          this.#polls.delete(upload);
          this.host.changed();
          return;
        }
        if (state.state === "failed") {
          row.failure = state.error || "transcode_failed";
          delete row.item.upload;
          this.#polls.delete(upload);
          this.host.changed();
          return;
        }
      } catch {
        /* try again on the next tick */
      }
      setTimeout(() => void tick(), POLL_DELAY);
    };
    void tick();
  }

  async #wakeLock(): Promise<void> {
    if (this.#wake && !this.#wake.released) return;
    try {
      this.#wake = (await navigator.wakeLock?.request("screen")) ?? null;
    } catch {
      this.#wake = null;
    }
  }

  // close stops following uploads; the server keeps waiting for their transcodes.
  close(): void {
    this.#closed = true;
    void this.#wake?.release().catch(() => {});
  }
}
