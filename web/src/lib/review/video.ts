// The countdown as a video, made frame by frame in this browser. Each frame is drawn
// at its own time and encoded, so a slow phone makes the same steady 30 frames a second, only
// more slowly. The optional home renderer uses this same timeline.
import { LENGTH } from "./countdown";
import { mp4, type Sample } from "./mp4";
import { HEIGHTS, WIDTH, type Shape } from "./pen";
import { startCountdown } from "./render";
import type { CountdownScene } from "./scene";

export const FPS = 30;
const HOLD = 150,
  KEY_EVERY = FPS;
/** Export widths in the order shown in the share sheet. */
export const WIDTHS = [2160, 1080, 720] as const;
export type VideoWidth = (typeof WIDTHS)[number];

export function videoHeight(shape: Shape, width: VideoWidth): number {
  return Math.round((HEIGHTS[shape] * width) / WIDTH / 2) * 2;
}

export interface Plan {
  config: VideoEncoderConfig;
  width: VideoWidth;
  height: number;
}

/** H.264 High profile at the level a size needs. */
function codec(width: number, height: number): string {
  const pixels = width * height;
  return pixels > 2_228_224 ? "avc1.640034" : pixels > 921_600 ? "avc1.64002A" : "avc1.64001F";
}

/** About 0.12 bits a pixel at 30 frames a second: 7.5 Mbit/s at 1080 by 1920. */
export const bitrate = (width: number, height: number) => Math.round(width * height * FPS * 0.12);

export function plans(shape: Shape): Plan[] {
  return WIDTHS.flatMap((width) => {
    const height = videoHeight(shape, width);
    const base = {
      codec: codec(width, height),
      width,
      height,
      bitrate: bitrate(width, height),
      framerate: FPS,
      avc: { format: "avc" as const },
    };
    return [
      { config: { ...base, hardwareAcceleration: "prefer-hardware" as const }, width, height },
      { config: base, width, height },
    ];
  });
}

/** Match the exact requested dimensions, using hardware when available. */
export async function bestPlan(shape: Shape, width: VideoWidth): Promise<Plan | null> {
  if (typeof VideoEncoder === "undefined" || typeof VideoFrame === "undefined") return null;
  for (const plan of plans(shape)) {
    if (plan.width !== width) continue;
    const answer = await VideoEncoder.isConfigSupported(plan.config).catch(() => null);
    if (answer?.supported) return plan;
  }
  return null;
}

/** Encodes the countdown into an MP4. progress gets 0 to 1. */
export async function encodeCountdown(
  scene: CountdownScene,
  shape: Shape,
  plan: Plan,
  signal: AbortSignal,
  progress: (part: number) => void,
): Promise<Blob> {
  const canvas = document.createElement("canvas"),
    run = startCountdown(canvas, scene, shape, plan.width);
  const samples: Sample[] = [];
  const got: { avcC: Uint8Array | null; failure: unknown } = { avcC: null, failure: null };
  const encoder = new VideoEncoder({
    output: (chunk, meta) => {
      const description = meta?.decoderConfig?.description;
      if (description && !got.avcC)
        got.avcC = new Uint8Array(
          ArrayBuffer.isView(description)
            ? description.buffer.slice(
                description.byteOffset,
                description.byteOffset + description.byteLength,
              )
            : description.slice(0),
        );
      const data = new Uint8Array(chunk.byteLength);
      chunk.copyTo(data);
      samples.push({ data, key: chunk.type === "key", time: chunk.timestamp });
    },
    error: (error) => {
      got.failure = error;
    },
  });
  try {
    encoder.configure(plan.config);
    const count = Math.ceil(((LENGTH + HOLD) * FPS) / 1000);
    for (let i = 0; i < count; i++) {
      signal.throwIfAborted();
      if (got.failure) throw got.failure;
      run.draw(Math.min(LENGTH, (i * 1000) / FPS));
      const frame = new VideoFrame(canvas, {
        timestamp: Math.round((i * 1e6) / FPS),
        duration: Math.round(1e6 / FPS),
      });
      try {
        encoder.encode(frame, { keyFrame: i % KEY_EVERY === 0 });
      } finally {
        frame.close();
      }
      while (encoder.encodeQueueSize > 4) {
        signal.throwIfAborted();
        if (got.failure) throw got.failure;
        await new Promise((resolve) => setTimeout(resolve, 5));
      }
      progress((i + 1) / count);
    }
    await encoder.flush();
    if (got.failure) throw got.failure;
  } finally {
    if (encoder.state !== "closed") encoder.close();
    canvas.width = canvas.height = 0;
  }
  if (!got.avcC) throw new Error("video_failed");
  return new Blob(
    [mp4({ width: plan.width, height: plan.height, fps: FPS, avcC: got.avcC, samples })],
    { type: "video/mp4" },
  );
}
