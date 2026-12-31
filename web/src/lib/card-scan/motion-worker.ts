import { motion, type Moved } from "./motion";
import { sizeOf, type Picture } from "./picture";
import type { MotionJob, MotionReply, ReadPath } from "./scan-protocol";

// Measures the camera's motion on its own thread. A small grey copy of each
// frame is read from the frame's own brightness plane, with no colour
// conversion; frames that cannot be read that way are scaled by the graphics
// processor in a canvas and the small result is read. On a mobile browser the
// first build, which drew each frame into a canvas kept in memory, spent 21 ms a
// frame reading; the brightness plane takes 6 ms and the scaling canvas 9 ms.
// Longer edge of the grey copy the motion is measured on.
const SMALL = 320;
let flow: ReturnType<typeof motion> | undefined,
  size = { width: 0, height: 0 },
  scaler: OffscreenCanvasRenderingContext2D | null | undefined;

function viaCanvas(picture: Picture) {
  if (
    scaler === undefined ||
    (scaler && (scaler.canvas.width !== size.width || scaler.canvas.height !== size.height))
  ) {
    // No `willReadFrequently`: that would keep the canvas in memory and make the
    // whole camera frame be copied out of the graphics processor to be scaled.
    scaler = new OffscreenCanvas(size.width, size.height).getContext("2d");
    if (scaler) scaler.imageSmoothingQuality = "low";
  }
  const ctx = scaler;
  if (!ctx) return null;
  ctx.drawImage(picture, 0, 0, size.width, size.height);
  return ctx.getImageData(0, 0, size.width, size.height);
}
// The brightness plane of a video frame in its own format, averaged down to the
// motion size. Planar and semi-planar formats (I420, NV12 and their kin) keep
// brightness as their first plane. Frames that are rotated or of another
// format return null and are read through a canvas instead.
async function viaPlanes(picture: Picture) {
  if (!("format" in picture) || !picture.format || !/^(I4|NV)/.test(picture.format)) return null;
  const rect = picture.visibleRect;
  if (!rect || rect.width !== picture.displayWidth || rect.height !== picture.displayHeight)
    return null;
  const bytes = new Uint8Array(picture.allocationSize()),
    layout = await picture.copyTo(bytes),
    plane = layout[0];
  if (!plane) return null;
  const grey = new Uint8Array(size.width * size.height),
    fx = rect.width / size.width,
    fy = rect.height / size.height;
  for (let y = 0; y < size.height; y++) {
    const top = Math.floor(y * fy),
      bottom = Math.max(top + 1, Math.floor((y + 1) * fy));
    for (let x = 0; x < size.width; x++) {
      const left = Math.floor(x * fx),
        right = Math.max(left + 1, Math.floor((x + 1) * fx));
      let sum = 0;
      for (let sy = top; sy < bottom; sy++)
        for (let sx = left, at = plane.offset + sy * plane.stride; sx < right; sx++)
          sum += bytes[at + sx] ?? 0;
      grey[y * size.width + x] = sum / ((bottom - top) * (right - left));
    }
  }
  return grey;
}

async function measure(job: MotionJob): Promise<Omit<MotionReply, "type" | "frame" | "ms">> {
  const full = sizeOf(job.picture),
    scale = SMALL / Math.max(full.width, full.height, 1),
    width = Math.max(32, Math.round(full.width * scale)),
    height = Math.max(32, Math.round(full.height * scale));
  if (!flow || size.width !== width || size.height !== height) {
    size = { width, height };
    flow = motion(width, height);
  }
  const began = performance.now(),
    grey = await viaPlanes(job.picture).catch(() => null),
    path: ReadPath = grey ? "planes" : "gpu",
    image = grey ? { data: grey, ...size } : viaCanvas(job.picture),
    read = performance.now() - began,
    moved: Moved = image
      ? flow.step(image, !!grey)
      : { shift: null, followed: 0, agreed: 0, corners: new Float32Array(0) };
  return {
    ...moved,
    path,
    readMs: read,
    flowMs: performance.now() - began - read,
    format: format(job.picture),
  };
}
const format = (picture: Picture) => ("format" in picture ? (picture.format ?? "none") : "bitmap");

self.onmessage = async (event: MessageEvent<MotionJob>) => {
  const job = event.data,
    began = performance.now();
  let result: Omit<MotionReply, "type" | "frame" | "ms"> = {
    shift: null,
    followed: 0,
    agreed: 0,
    corners: new Float32Array(0),
    path: "gpu",
    readMs: 0,
    flowMs: 0,
    format: "",
  };
  try {
    result = await measure(job);
  } catch {
    flow = undefined;
  }
  job.picture.close();
  self.postMessage({
    type: "moved",
    frame: job.frame,
    ms: performance.now() - began,
    ...result,
  } satisfies MotionReply);
};
