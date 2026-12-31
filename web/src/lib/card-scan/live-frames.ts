import { trail, type Moved } from "./motion";
import type { Picture } from "./picture";
import type { PlaneMap } from "./quad";
import type { MotionJob, MotionReply } from "./scan-protocol";

// One camera frame handed to a worker, and that frame's number.
export interface Shot {
  frame: number;
  picture: Promise<Picture>;
}
export interface FrameClock {
  // A picture of the next camera frame whose motion is measured.
  shot(): Promise<Shot | null>;
  // How the picture moved from an earlier frame to the newest measured one, or
  // null when it could not be followed that far.
  since(frame: number): PlaneMap | null;
  latest(): number;
  // Since the last call, the per-frame callbacks that ran,
  // the frames the page presented, and the frames passed over because the motion
  // worker was still busy. Resets the counts.
  counts(): { calls: number; presented: number; busy: number };
}
export interface FrameReport extends Moved {
  frame: number;
  // Frame read method and time spent reading the frame and tracking movement.
  path: string;
  readMs: number;
  flowMs: number;
  format: string;
  // How the frame reached the workers: shared as a video frame, or copied as a bitmap.
  shared: boolean;
  // Time the motion worker took, and time from the camera frame to this report.
  ms: number;
  wait: number;
}

// Pictures of the newest camera frame, one for each taker. A video frame is
// made once and shared without copying. Bitmaps are the fallback, also when a
// video frame is not the upright picture the page shows: the outlines are in
// that picture's coordinates.
function pictures(
  video: HTMLVideoElement,
  count: number,
): { shared: boolean; made: Promise<Picture>[] } {
  if (typeof VideoFrame !== "undefined") {
    try {
      const first = new VideoFrame(video);
      if (first.displayWidth === video.videoWidth && first.displayHeight === video.videoHeight) {
        const all: Picture[] = [first];
        while (all.length < count) all.push(first.clone());
        if (!count) first.close();
        return {
          shared: true,
          made: all.slice(0, count).map((picture) => Promise.resolve(picture)),
        };
      }
      first.close();
    } catch {
      // No frame could be made this way.
    }
  }
  return { shared: false, made: Array.from({ length: count }, () => createImageBitmap(video)) };
}

// The worker that measures the camera's motion. Without it frames are still
// numbered and handed out, and every step counts as lost.
function motionLink(signal: AbortSignal, answer: (reply: MotionReply) => void) {
  let worker: Worker | undefined,
    sent = 0;
  try {
    worker = new Worker(new URL("./motion-worker.ts", import.meta.url), { type: "module" });
    worker.onmessage = (event: MessageEvent<MotionReply>) => {
      sent = 0;
      answer(event.data);
    };
    worker.onerror = () => (worker = undefined);
  } catch {
    worker = undefined;
  }
  signal.addEventListener("abort", () => worker?.terminate(), { once: true });
  return {
    available: () => !!worker,
    // Busy with the frame before. A frame that takes over half a second is given up on.
    busy: () => sent > 0 && performance.now() - sent < 500,
    send(job: MotionJob) {
      sent = performance.now();
      worker?.postMessage(job, [job.picture]);
    },
  };
}

// Counts of per-frame callbacks, presented frames and frames passed over.
function tallies() {
  let calls = 0,
    presented = 0,
    busy = 0,
    last = -1;
  return {
    // Count one callback; false when its frame is passed over.
    call(skip: boolean) {
      calls++;
      if (skip) busy++;
      return !skip;
    },
    present(frames: number | undefined) {
      if (frames === undefined) return;
      if (last >= 0) presented += frames - last;
      last = frames;
    },
    take() {
      const out = { calls, presented, busy };
      calls = presented = busy = 0;
      return out;
    },
  };
}

const LOST_MOVE: Moved = { shift: null, followed: 0, agreed: 0, corners: new Float32Array(0) };

function startVideoLoop(
  video: HTMLVideoElement,
  signal: AbortSignal,
  onStep: (byVideo: boolean, presentedFrames: number | undefined) => void,
) {
  let byVideo = "requestVideoFrameCallback" in video,
    last = performance.now(),
    round = 0;
  function schedule() {
    const mine = ++round;
    const run = (_now?: number, metadata?: { presentedFrames?: number }) => {
      if (signal.aborted || mine !== round) return;
      last = performance.now();
      try {
        onStep(byVideo, metadata?.presentedFrames);
      } finally {
        schedule();
      }
    };
    if (byVideo) video.requestVideoFrameCallback(run);
    else requestAnimationFrame(run);
  }
  // Some browsers stop per-frame callbacks for a video they consider hidden.
  const watch = setInterval(() => {
    if (!byVideo || performance.now() - last < 600) return;
    byVideo = false;
    schedule();
  }, 300);
  signal.addEventListener("abort", () => clearInterval(watch), { once: true });
  schedule();
}

// Runs once for every frame the camera delivers. The frame is numbered, sent to
// the motion worker and handed to whoever asked for a picture. Nothing reads
// pixels on the page's thread. `each` is called when the motion of a frame is
// known, so outlines can be moved; a result measured on an older frame can be
// carried to the newest one.
export function frameClock(
  video: HTMLVideoElement,
  signal: AbortSignal,
  each: (report: FrameReport) => void,
): FrameClock {
  const path = trail(),
    waiting: ((shot: Shot | null) => void)[] = [],
    taken = new Map<number, { at: number; shared: boolean }>(),
    tally = tallies();
  let shown = -1,
    serial = 0;
  const report = (
    frame: number,
    moved: Moved & Partial<Pick<FrameReport, "path" | "readMs" | "flowMs" | "format">>,
    ms: number,
  ) => {
    const from = taken.get(frame);
    path.set(frame, moved.shift);
    each({
      path: "",
      readMs: 0,
      flowMs: 0,
      format: "",
      ...moved,
      frame,
      ms,
      shared: from?.shared ?? false,
      wait: performance.now() - (from?.at ?? performance.now()),
    });
    taken.delete(frame);
  };
  const link = motionLink(signal, (reply) => report(reply.frame, reply, reply.ms));

  function tick(byVideo: boolean) {
    if (video.readyState < 2 || !video.videoWidth) return;
    // Without per-frame callbacks the redraws of the page are used; skip repeats of one frame.
    if (!byVideo && video.currentTime === shown) return;
    shown = video.currentTime;
    // The frame before is still being measured: this one is passed over.
    if (!tally.call(link.available() && link.busy())) return;
    const frame = ++serial,
      wants = waiting.splice(0),
      { shared, made } = pictures(video, wants.length + (link.available() ? 1 : 0)),
      own = link.available() ? made.shift() : undefined;
    taken.set(frame, { at: performance.now(), shared });
    wants.forEach((give, i) => {
      const picture = made[i];
      give(picture ? { frame, picture } : null);
    });
    if (own)
      void own
        .then((picture) => link.send({ type: "frame", frame, picture }))
        .catch(() => report(frame, LOST_MOVE, 0));
    else report(frame, LOST_MOVE, 0);
  }
  signal.addEventListener(
    "abort",
    () => {
      for (const give of waiting.splice(0)) give(null);
    },
    { once: true },
  );
  startVideoLoop(video, signal, (byVideo, presentedFrames) => {
    tally.present(presentedFrames);
    tick(byVideo);
  });
  return {
    shot: () => new Promise((give) => (signal.aborted ? give(null) : waiting.push(give))),
    since: (frame) => path.since(frame),
    counts: tally.take,
    latest: () => path.latest(),
  };
}
