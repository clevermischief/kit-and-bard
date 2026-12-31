import { greyGrid, lookalikeWeights } from "./agreement";
import { referencePoints } from "./keypoints";
import { judgePlacements } from "./locate";
import { sizeOf } from "./picture";
import type { Print } from "./point-index";
import { openStore, pack, unpack } from "./print-store";
import type { CoverExport, ScanJob, ScanReply } from "./scan-protocol";
import { wasmIndexAdd, wasmIndexBuild, wasmIndexClear, wasmLocate } from "./wasm";

type Search = Extract<ScanJob, { type: "photo" }>;

// A camera frame arrives as a picture and is reduced here, so the page never touches its pixels.
function pixelsOf(job: Search) {
  if (job.image) return job.image;
  if (!job.picture) return null;
  const full = sizeOf(job.picture),
    scale = Math.min(1, (job.size ?? 1280) / Math.max(full.width, full.height, 1)),
    canvas = new OffscreenCanvas(
      Math.max(1, Math.round(full.width * scale)),
      Math.max(1, Math.round(full.height * scale)),
    ),
    ctx = canvas.getContext("2d", { willReadFrequently: true });
  ctx?.drawImage(job.picture, 0, 0, canvas.width, canvas.height);
  job.picture.close();
  return ctx?.getImageData(0, 0, canvas.width, canvas.height) ?? null;
}

function weightsSignature(prints: readonly Print[]): string {
  return prints.map((p) => p.key ?? "").join("\n");
}

function emptyFound(id: number): ScanReply {
  return {
    type: "found",
    id,
    faces: [],
    ms: 0,
    stats: { width: 0, height: 0, points: 0, pixelsMs: 0, featuresMs: 0, matchMs: 0 },
    covers: [],
  };
}

function exportsFor(
  keys: (string | undefined)[],
  prints: readonly Print[],
  currentWeights: readonly Float32Array[],
  sent: Set<string>,
): CoverExport[] {
  const out: CoverExport[] = [];
  for (const key of keys) {
    const at = key && !sent.has(key) ? prints.findIndex((print) => print.key === key) : -1;
    const print = prints[at];
    if (!key || !print) continue;
    sent.add(key);
    out.push({ key, cover: pack(key, print.anchors, print.grid), weights: currentWeights[at] });
  }
  return out;
}

async function resolveWeights(
  prints: readonly Print[],
  store: ReturnType<typeof openStore> | undefined,
): Promise<Float32Array[]> {
  const keyed = prints.length > 0 && prints.every((p) => !!p.key);
  const sig = keyed ? weightsSignature(prints) : "";
  const cached = keyed && store ? await (await store).readWeights(sig) : null;
  if (cached && cached.length === prints.length) return cached;
  const fresh = lookalikeWeights(prints.map((p) => p.grid));
  if (keyed && store) await (await store).writeWeights(sig, fresh);
  return fresh;
}

interface SearchState {
  prints: readonly Print[];
  weights: readonly Float32Array[];
  sent: Set<string>;
}

function runSearch(job: Search, image: ImageData, state: SearchState, began: number): ScanReply {
  const read = performance.now(),
    located = wasmLocate(image.data, image.width, image.height),
    matched = performance.now(),
    faces = judgePlacements(image, located.places, state.prints, state.weights),
    done = performance.now();
  return {
    type: "found",
    id: job.id,
    faces,
    ms: Math.round(done - began),
    stats: {
      width: image.width,
      height: image.height,
      points: located.points,
      pixelsMs: Math.round(read - began),
      featuresMs: Math.round(matched - read),
      matchMs: Math.round(done - matched),
    },
    covers: job.live
      ? exportsFor(
          faces.map((face) => face.via),
          state.prints,
          state.weights,
          state.sent,
        )
      : [],
  };
}

function serve(reply: (message: ScanReply) => void) {
  const prints: Print[] = [],
    sent = new Set<string>();
  let weights: Float32Array[] | undefined,
    dirty = true,
    store: ReturnType<typeof openStore> | undefined;

  async function build() {
    if (!dirty && weights) return weights;
    wasmIndexClear();
    for (const print of prints) wasmIndexAdd(print.anchors);
    wasmIndexBuild();
    weights = await resolveWeights(prints, store);
    dirty = false;
    return weights;
  }
  async function restore(wanted: { key: string; ids: string[] }[]) {
    store ??= openStore();
    const kept = await (await store).read(wanted.map((cover) => cover.key)),
      missing: string[] = [];
    for (const cover of wanted) {
      const stored = kept.get(cover.key),
        print = stored && unpack(stored);
      if (print) prints.push({ ids: cover.ids, key: cover.key, ...print });
      else missing.push(cover.key);
    }
    dirty = true;
    reply({ type: "restored", missing });
  }
  async function reference(job: Extract<ScanJob, { type: "reference" }>) {
    const anchors = referencePoints(job.image, job.sizes ?? 2),
      grid = greyGrid(job.image);
    if (anchors.x.length >= 7) {
      prints.push({ ids: job.ids, anchors, grid, ...(job.key ? { key: job.key } : {}) });
      dirty = true;
      if (job.key) await (await (store ??= openStore())).write(pack(job.key, anchors, grid));
    }
    if (job.key) reply({ type: "added", key: job.key });
  }
  async function search(job: Search) {
    const began = performance.now(),
      image = pixelsOf(job),
      currentWeights = await build();
    if (!image || !prints.length) {
      reply(emptyFound(job.id));
      return;
    }
    reply(runSearch(job, image, { prints, weights: currentWeights, sent }, began));
  }
  return async function handle(job: ScanJob) {
    if (job.type === "restore") return restore(job.covers);
    if (job.type === "reference") return reference(job);
    if (job.type === "photo") return search(job);
    await build();
    reply({ type: "ready", cards: new Set(prints.flatMap((print) => print.ids)).size });
    if (job.keep && store) await (await store).keepOnly(new Set(job.keep));
  };
}

const handle = serve((message) => self.postMessage(message));
// One job at a time, in the order sent: a photo waits for the covers before it.
let queue = Promise.resolve();
self.onmessage = (event: MessageEvent<ScanJob>) => {
  const job = event.data;
  queue = queue
    .then(() => handle(job))
    .catch(() =>
      self.postMessage({
        type: "failed",
        job: job.type,
        ...(job.type === "photo" ? { id: job.id } : {}),
      } satisfies ScanReply),
    );
};
