import { isLocalArtwork, isPhotoURL } from "../artwork";
import type { LibraryCard } from "../api/types.gen";
import { artworkScale, canvas, type Crop } from "./photo";
import type { Picture } from "./picture";
import type { CoverExport, Found, ScanJob, ScanReply } from "./scan-protocol";

export interface IndexProgress {
  phase: "preparing" | "ready" | "stopped";
  // Distinct cover pictures in the visible library, and how many are in the index so far.
  covers: number;
  done: number;
  // Covers that were already kept on this device, and library cards the index stands for.
  kept: number;
  cards: number;
  // Duration of the latest search in the worker.
  lastMs: number;
}

async function coverPixels(url: string, signal: AbortSignal) {
  const response = await fetch(url, {
    signal: AbortSignal.any([signal, AbortSignal.timeout(8000)]),
  });
  if (!response.ok) return null;
  const blob = await response.blob();
  if (!blob.size || blob.size > 10 * 1024 * 1024) return null;
  const bitmap = await createImageBitmap(blob, {
    resizeWidth: 160,
    resizeHeight: 250,
    resizeQuality: "high",
  });
  try {
    const ctx = canvas(160, 250);
    ctx.drawImage(bitmap, 0, 0);
    return ctx.getImageData(0, 0, 160, 250);
  } finally {
    bitmap.close();
  }
}

// Library cards grouped by cover picture; cards that share a picture share a fingerprint.
function coversOf(cards: readonly LibraryCard[]) {
  const byCover = new Map<string, string[]>();
  for (const card of cards) {
    for (const url of new Set([card.cover_url, card.digital_cover_url, card.photo_url])) {
      if (!url || (!isLocalArtwork(url) && !isPhotoURL(url))) continue;
      const ids = byCover.get(url);
      if (ids) ids.push(card.id);
      else byCover.set(url, [card.id]);
    }
  }
  return byCover;
}
// Read cover pictures three at a time. A cover that cannot be read is reported as null.
type Preview = (key: string, image: ImageData) => void;
async function readCovers(
  keys: string[],
  signal: AbortSignal,
  each: (key: string, image: ImageData | null) => void,
  preview?: Preview,
) {
  const queue = keys.values();
  async function reader() {
    for (const key of queue) {
      let image: ImageData | null = null;
      try {
        image = await coverPixels(key, signal);
      } catch {
        if (signal.aborted) return;
      }
      if (signal.aborted) return;
      if (image) preview?.(key, image);
      each(key, image);
    }
  }
  await Promise.all([reader(), reader(), reader()]);
}

// The matcher works on at most 1280 pixels along the longer edge.
function searchPixels(source: HTMLCanvasElement) {
  const scale = artworkScale(source),
    ctx = canvas(source.width * scale, source.height * scale);
  ctx.drawImage(source, 0, 0, ctx.canvas.width, ctx.canvas.height);
  return ctx.getImageData(0, 0, ctx.canvas.width, ctx.canvas.height);
}

// Searches that are waiting for the worker's answer.
function searches(stuck: () => void) {
  const waiting = new Map<number, (found: Found | null) => void>();
  let serial = 0;
  return {
    ask(send: (id: number) => void) {
      const id = ++serial;
      return new Promise<Found | null>((resolve) => {
        // A search this slow means the worker is stuck. Say so instead of waiting quietly.
        const timer = setTimeout(stuck, 20000);
        waiting.set(id, (found) => {
          clearTimeout(timer);
          waiting.delete(id);
          resolve(found);
        });
        send(id);
      });
    },
    answer: (id: number, found: Found | null) => waiting.get(id)?.(found),
    abandon() {
      for (const answer of [...waiting.values()]) answer(null);
    },
  };
}

interface SearchBridge {
  ready: Promise<boolean>;
  hasWorker: () => boolean;
  calls: ReturnType<typeof searches>;
  post: (job: ScanJob, transfer?: Transferable[]) => void;
}

function searchClient(bridge: SearchBridge) {
  // A still photo, with timing and match diagnostics.
  async function findAll(source: HTMLCanvasElement) {
    if (!(await bridge.ready) || !bridge.hasWorker()) return null;
    const image = searchPixels(source);
    return bridge.calls.ask((id) => bridge.post({ type: "photo", id, image }, [image.data.buffer]));
  }
  // A camera frame handed over as a picture, to be searched at `size` pixels on its longer edge; the answer carries the found covers' fingerprints.
  async function findLive(picture: Picture, size: number) {
    if ((await bridge.ready) && bridge.hasWorker())
      return bridge.calls.ask((id) =>
        bridge.post({ type: "photo", id, picture, size, live: true }, [picture]),
      );
    picture.close();
    return null;
  }
  const find = async (source: HTMLCanvasElement): Promise<Crop[]> =>
    (await findAll(source))?.faces ?? [];
  return { find, findAll, findLive };
}

function startGeometryWorker(
  byCover: ReadonlyMap<string, string[]>,
  onMessage: (reply: ScanReply) => void,
  onStop: () => void,
): Worker | undefined {
  try {
    const worker = new Worker(new URL("./geometry-worker.ts", import.meta.url), { type: "module" });
    worker.onerror = onStop;
    worker.onmessage = (event: MessageEvent<ScanReply>) => onMessage(event.data);
    worker.postMessage({
      type: "restore",
      covers: [...byCover].map(([key, ids]) => ({ key, ids })),
    } satisfies ScanJob);
    return worker;
  } catch {
    onStop();
    return undefined;
  }
}

// One matching index for the whole scanner. It is rebuilt from the current
// visible library every time, so a card that is no longer listed cannot match.
// Covers already described on this device are restored without the network;
// only new ones are read. No search runs until every cover is in.
export function scanIndex(
  cards: readonly LibraryCard[],
  report: (progress: IndexProgress) => void,
  preview?: Preview,
) {
  const byCover = coversOf(cards),
    controller = new AbortController(),
    calls = searches(() => end("stopped")),
    handed = new Map<string, CoverExport>();
  const progress: IndexProgress = {
    phase: "preparing",
    covers: byCover.size,
    done: 0,
    kept: 0,
    cards: 0,
    lastMs: 0,
  };
  let worker: Worker | undefined,
    settle: (ready: boolean) => void = () => undefined;
  const ready = new Promise<boolean>((resolve) => (settle = resolve));
  const tell = () => report({ ...progress });
  const post = (job: ScanJob, transfer: Transferable[] = []) => worker?.postMessage(job, transfer);

  function end(phase: "stopped" | null) {
    worker?.terminate();
    worker = undefined;
    controller.abort();
    calls.abandon();
    settle(false);
    if (!phase) return;
    progress.phase = phase;
    tell();
  }
  async function read(missing: string[]) {
    await readCovers(
      missing,
      controller.signal,
      (key, image) => {
        if (image)
          post({ type: "reference", key, ids: byCover.get(key) ?? [], image }, [image.data.buffer]);
        else {
          progress.done++;
          tell();
        }
      },
      preview,
    );
    if (!controller.signal.aborted) post({ type: "finish", keep: [...byCover.keys()] });
  }
  function receive(message: ScanReply) {
    if (message.type === "restored") {
      progress.kept = progress.done = progress.covers - message.missing.length;
      if (message.missing.length) void navigator.storage?.persist?.().catch(() => false);
      void read(message.missing);
    } else if (message.type === "added") progress.done++;
    else if (message.type === "ready") {
      progress.phase = "ready";
      progress.cards = message.cards;
      settle(true);
    } else if (message.type === "found") {
      progress.lastMs = message.ms;
      for (const cover of message.covers) handed.set(cover.key, cover);
      calls.answer(message.id, message);
    } else if (message.type === "failed" && message.id !== undefined)
      calls.answer(message.id, null);
    else return end("stopped");
    tell();
  }
  worker = startGeometryWorker(byCover, receive, () => end("stopped"));
  tell();
  const client = searchClient({ ready, hasWorker: () => !!worker, calls, post });
  return {
    ...client,
    cover: (key: string) => handed.get(key),
    isReady: () => progress.phase === "ready",
    close: () => end(null),
  };
}
