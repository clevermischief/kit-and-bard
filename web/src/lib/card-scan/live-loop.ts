import { frameClock, type FrameClock } from "./live-frames";
import { tracker, type LiveMark, type Track } from "./live-tracks";
import { canvas, type Crop } from "./photo";
import type { Picture } from "./picture";
import type { CoverExport, FollowJob, FollowReply, Found } from "./scan-protocol";
import { FULL, searchSizes } from "./search-sizes";
import { observeFace, type LiveFace } from "./sweep";

// The live view runs three things, each on its own worker. On every camera
// frame the picture's motion is measured and every outline is moved with it
// (live-frames.ts), so outlines stay on their cards while the phone moves. A
// search looks at a whole frame against every cover. A follower re-measures the
// cards already found, a few at a time. Search and follower answers describe an
// older frame and are carried to the present one by the motion in between. The
// page's own thread only passes frames along and draws.
// The follower looks at this many cards at a time. On a typical phone camera, a look
// took about 30 ms a card, and eight at once made every answer a third of a
// second old.
const BATCH = 4;

export interface LiveDeps {
  ready(): boolean;
  findLive(picture: Picture, size: number): Promise<Found | null>;
  // The fingerprint of a cover a search has found, for the follower.
  cover(key: string): CoverExport | undefined;
  save(face: LiveFace, id: string, row?: number): number | undefined;
  display(marks: LiveMark[]): void;
  failed(): void;
}
interface Loop {
  video: HTMLVideoElement;
  signal: AbortSignal;
  deps: LiveDeps;
  state: ReturnType<typeof tracker>;
  link: ReturnType<typeof followerLink>;
  clock: FrameClock;
}

const pause = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms));
function faceBox(track: Track): Crop {
  const xs = track.corners.map((p) => p.x),
    ys = track.corners.map((p) => p.y);
  return {
    left: Math.max(0, Math.min(...xs)),
    right: Math.min(100, Math.max(...xs)),
    top: Math.max(0, Math.min(...ys)),
    bottom: Math.min(100, Math.max(...ys)),
    corners: track.corners,
    ...(track.id ? { verifiedID: track.id } : {}),
    ...(track.candidates.length ? { candidates: track.candidates } : {}),
  };
}

// The worker that follows found cards. Without it the view still works, a search at a time.
function followerLink(signal: AbortSignal) {
  let worker: Worker | undefined,
    serial = 0,
    answer: ((reply: FollowReply | null) => void) | undefined;
  try {
    worker = new Worker(new URL("./follow-worker.ts", import.meta.url), { type: "module" });
    worker.onmessage = (event: MessageEvent<FollowReply>) => answer?.(event.data);
    worker.onerror = () => {
      worker = undefined;
      answer?.(null);
    };
  } catch {
    worker = undefined;
  }
  signal.addEventListener("abort", () => worker?.terminate(), { once: true });
  const post = (job: FollowJob, transfer: Transferable[] = []) =>
    worker?.postMessage(job, transfer);
  return {
    available: () => !!worker,
    track: (cover: CoverExport) => post({ type: "track", ...cover }),
    drop: (key: string) => post({ type: "drop", key }),
    frame(picture: Picture, tracks: Extract<FollowJob, { type: "frame" }>["tracks"]) {
      return new Promise<FollowReply | null>((resolve) => {
        answer = resolve;
        post({ type: "frame", id: ++serial, picture, tracks }, [picture]);
        if (!worker) resolve(null);
      });
    },
  };
}

// Add confirmed cards, and close matches that held steady, to the scan.
function keep(loop: Loop, ready: Track[]) {
  if (!ready.length) return;
  const { video } = loop,
    scale = Math.min(1, FULL / Math.max(video.videoWidth, video.videoHeight)),
    ctx = canvas(video.videoWidth * scale, video.videoHeight * scale);
  ctx.drawImage(video, 0, 0, ctx.canvas.width, ctx.canvas.height);
  for (const track of ready) {
    if (!loop.state.tracks.has(track.key)) continue;
    const face = observeFace(ctx.canvas, faceBox(track)),
      row = face ? loop.deps.save(face, track.id, track.row) : undefined;
    // An unreadable or blank face is not asked about again.
    track.row = row ?? track.row ?? -1;
  }
}

async function searching(loop: Loop) {
  const { signal, deps, state, link, clock } = loop,
    sizes = searchSizes();
  while (!signal.aborted) {
    if (!deps.ready()) {
      await pause(120);
      continue;
    }
    const size = sizes.next(state.settled()),
      shot = await clock.shot();
    if (!shot) return;
    const found = await deps.findLive(await shot.picture, size);
    if (signal.aborted) return;
    if (!found) return deps.failed();
    const since = clock.since(shot.frame),
      merged = state.seen(found.faces, link.available(), since, shot.frame);
    sizes.saw(size, found);
    for (const key of merged.dropped) link.drop(key);
    for (const key of merged.fresh) {
      const cover = deps.cover(key);
      if (cover) link.track(cover);
    }
    keep(loop, merged.ready);
    // Search again at once while cards are appearing or going; ease off when the view is known.
    await pause(state.settled() ? 220 : 20);
  }
}

async function following(loop: Loop) {
  const { signal, state, link, clock } = loop;
  while (!signal.aborted) {
    if (!link.available() || !state.tracks.size) {
      await pause(60);
      continue;
    }
    const shot = await clock.shot();
    if (!shot) return;
    // Read in the same turn as the frame is taken: the outlines are then no more
    // than the frames still being measured behind it.
    const tracks = state.wanted(BATCH).map((t) => ({
      key: t.key,
      corners: t.corners,
      wide: t.misses > 0 || t.adrift > 0,
      placed: t.placed,
    }));
    const reply = await link.frame(await shot.picture, tracks);
    if (signal.aborted || !reply) return;
    const since = clock.since(shot.frame),
      result = state.followed(reply.tracks, { since, frame: shot.frame });
    for (const key of result.dropped) link.drop(key);
    keep(loop, result.ready);
    // Confirmed cards are carried by the camera's motion; they need re-measuring less often.
    await pause(state.settled() ? 60 : 4);
  }
}

export function liveLoop(video: HTMLVideoElement, signal: AbortSignal, deps: LiveDeps) {
  const state = tracker(() => performance.now()),
    link = followerLink(signal);
  const clock = frameClock(video, signal, (report) => {
    for (const key of state.moved(report)) link.drop(key);
    deps.display(state.marks());
  });
  const loop: Loop = { video, signal, deps, state, link, clock };
  const guard = (run: Promise<void>) =>
    void run.catch(() => {
      if (!signal.aborted) deps.failed();
    });
  guard(searching(loop));
  guard(following(loop));
}
