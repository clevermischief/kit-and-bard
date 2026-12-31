import { follow, target, windowFor, type Look, type Target } from "./follow";
import type { Point } from "./photo";
import { sizeOf, type Picture } from "./picture";
import { unpack } from "./print-store";
import type { FollowJob, FollowReply } from "./scan-protocol";

// Follows cards the search has already found, on its own thread, so outlines keep
// up with the camera while the next search is still running.
const targets = new Map<string, Target>();
let canvas: OffscreenCanvas | undefined;

const unseen: Look = { found: null, detail: 0 };
function locate(picture: Picture, track: { key: string; corners: Point[]; wide: boolean }): Look {
  const frame = sizeOf(picture),
    goal = targets.get(track.key),
    window = goal && windowFor(track.corners, frame, track.wide);
  if (!goal || !window) return unseen;
  const width = Math.max(40, Math.round(window.width * window.scale)),
    height = Math.max(40, Math.round(window.height * window.scale));
  canvas ??= new OffscreenCanvas(width, height);
  canvas.width = width;
  canvas.height = height;
  const ctx = canvas.getContext("2d", { willReadFrequently: true });
  if (!ctx) return unseen;
  // The part of the window outside the frame stays blank; the rest keeps its place.
  ctx.drawImage(picture, window.x, window.y, window.width, window.height, 0, 0, width, height);
  return follow(ctx.getImageData(0, 0, width, height), window, frame, goal);
}

self.onmessage = (event: MessageEvent<FollowJob>) => {
  const job = event.data;
  if (job.type === "drop") {
    targets.delete(job.key);
    return;
  }
  if (job.type === "track") {
    const print = unpack(job.cover);
    if (print) targets.set(job.key, target({ ids: [], ...print }, job.weights));
    return;
  }
  const began = performance.now();
  const tracks: FollowReply["tracks"] = job.tracks.map((track) => {
    try {
      return { key: track.key, placed: track.placed, look: locate(job.picture, track) };
    } catch {
      return { key: track.key, placed: track.placed, look: unseen };
    }
  });
  job.picture.close();
  self.postMessage({
    type: "followed",
    id: job.id,
    ms: Math.round(performance.now() - began),
    tracks,
  } satisfies FollowReply);
};
