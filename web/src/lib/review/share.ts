// Browser-rendered review files and the final handoff to the device’s share sheet.
import type { ReviewCard, Scene } from "./scene";
import type { Shape } from "./pen";
import { LENGTH } from "./countdown";
import { drawPicture, drawVideoCover, startCountdown } from "./render";
import { bestPlan, encodeCountdown, WIDTHS, type VideoWidth } from "./video";

export const FILE_WIDTH = 1080;
const VIDEO_WIDTH = 720,
  FRAMES = 30,
  HOLD = 150;

export function fileName(scene: Scene, card: ReviewCard | "video-cover", end: string): string {
  return `kit-and-bard-${scene.kind}-${scene.report.first}-${card.replace("_", "-")}.${end}`;
}

export async function pictureFile(
  card: ReviewCard | "video-cover",
  scene: Scene,
  shape: Shape,
): Promise<File> {
  const canvas = document.createElement("canvas");
  if (card === "video-cover") drawVideoCover(canvas, scene, shape, FILE_WIDTH);
  else drawPicture(canvas, card, scene, shape, FILE_WIDTH);
  const blob = await new Promise<Blob | null>((resolve) => canvas.toBlob(resolve, "image/png"));
  canvas.width = canvas.height = 0; // gives a phone its memory back at once
  if (!blob) throw new Error("picture_failed");
  return new File([blob], fileName(scene, card, "png"), { type: "image/png" });
}

/** The MP4 this browser can record, or "" when it cannot: social apps take nothing else. */
export function videoType(): string {
  if (typeof MediaRecorder === "undefined" || !("captureStream" in HTMLCanvasElement.prototype))
    return "";
  return (
    [
      "video/mp4;codecs=avc1.42E01F",
      "video/mp4;codecs=avc1.640028",
      "video/mp4;codecs=avc1",
      "video/mp4",
    ].find((type) => MediaRecorder.isTypeSupported(type)) ?? ""
  );
}

export async function deviceWidths(shape: Shape): Promise<VideoWidth[]> {
  const recorder = videoType();
  const widths: VideoWidth[] = [];
  for (const width of WIDTHS) {
    if ((await bestPlan(shape, width)) || (width === VIDEO_WIDTH && recorder)) widths.push(width);
  }
  return widths;
}

/** Only the exact selected size may be handed to the share sheet. */
export async function videoFile(
  scene: Scene,
  shape: Shape,
  width: VideoWidth,
  signal: AbortSignal,
  progress: (part: number) => void,
): Promise<File> {
  const plan = await bestPlan(shape, width);
  if (plan)
    return new File(
      [await encodeCountdown(scene, shape, plan, signal, progress)],
      fileName(scene, "countdown", "mp4"),
      { type: "video/mp4" },
    );
  if (width !== VIDEO_WIDTH) throw new Error("video_unavailable");
  return recordedFile(scene, shape, signal, progress);
}

/** Records the countdown as it plays, which takes its twelve seconds. The browser writes it in
 * pieces, which some apps cut short; only for browsers without an encoder. */
async function recordedFile(
  scene: Scene,
  shape: Shape,
  signal: AbortSignal,
  progress: (part: number) => void,
): Promise<File> {
  const canvas = document.createElement("canvas"),
    type = videoType();
  if (!type) throw new Error("video_unavailable");
  const run = startCountdown(canvas, scene, shape, VIDEO_WIDTH);
  run.draw(0);
  const stream = canvas.captureStream(FRAMES),
    recorder = new MediaRecorder(stream, { mimeType: type, videoBitsPerSecond: 6_000_000 }),
    parts: Blob[] = [];
  recorder.ondataavailable = (event) => {
    if (event.data.size) parts.push(event.data);
  };
  const stopped = new Promise<void>((resolve, reject) => {
    recorder.onstop = () => resolve();
    recorder.onerror = () => reject(new Error("video_failed"));
  });
  recorder.start(1000);
  try {
    await play(run.draw, signal, progress);
  } finally {
    if (recorder.state !== "inactive") recorder.stop();
    stream.getTracks().forEach((track) => track.stop());
  }
  await stopped;
  const size = parts.reduce((sum, part) => sum + part.size, 0);
  if (!size) throw new Error("video_failed");
  return new File(parts, fileName(scene, "countdown", "mp4"), { type: "video/mp4" });
}

/** Draws the countdown in real time. A page that goes to the background stops drawing, which
 * would leave a gap in the recording, so that ends it. */
export function play(
  draw: (t: number) => void,
  signal: AbortSignal,
  progress: (part: number) => void,
): Promise<void> {
  return new Promise((resolve, reject) => {
    const start = performance.now();
    let frame = 0;
    const hidden = () => {
      if (document.hidden) stop(new Error("video_interrupted"));
    };
    const aborted = () => stop(new DOMException("aborted", "AbortError"));
    const stop = (error?: Error) => {
      cancelAnimationFrame(frame);
      document.removeEventListener("visibilitychange", hidden);
      signal.removeEventListener("abort", aborted);
      if (error) reject(error);
      else resolve();
    };
    const step = (now: number) => {
      const t = Math.max(0, now - start);
      draw(Math.min(LENGTH, t));
      progress(Math.min(1, t / LENGTH));
      if (t >= LENGTH + HOLD) stop();
      else frame = requestAnimationFrame(step);
    };
    if (signal.aborted) {
      aborted();
      return;
    }
    document.addEventListener("visibilitychange", hidden);
    signal.addEventListener("abort", aborted);
    frame = requestAnimationFrame(step);
  });
}

/** Whether the phone's share sheet takes these files. It needs HTTPS. */
export function canShare(files: File[]): boolean {
  return (
    files.length > 0 &&
    typeof navigator.share === "function" &&
    typeof navigator.canShare === "function" &&
    navigator.canShare({ files })
  );
}

/** Opens the share sheet. Must run straight from a tap, with the files already made. */
export async function shareFiles(files: File[]): Promise<void> {
  try {
    await navigator.share({ files });
  } catch (error) {
    if (!(error instanceof DOMException && error.name === "AbortError")) throw error;
  } // closing the sheet is not a failure
}

export function saveFiles(files: File[]): void {
  files.forEach((file, i) =>
    setTimeout(() => {
      const url = URL.createObjectURL(file),
        link = document.createElement("a");
      link.href = url;
      link.download = file.name;
      link.click();
      setTimeout(() => URL.revokeObjectURL(url), 10000);
    }, i * 400),
  ); // browsers drop downloads started in the same moment
}
