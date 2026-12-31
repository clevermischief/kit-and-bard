// A camera frame on its way to a worker. Where the browser has video frames
// (WebCodecs) one is used, because making and sharing it copies no pixels; a
// bitmap is the fallback.
export type Picture = VideoFrame | ImageBitmap;

export function sizeOf(picture: Picture) {
  return "displayWidth" in picture
    ? { width: picture.displayWidth, height: picture.displayHeight }
    : { width: picture.width, height: picture.height };
}
