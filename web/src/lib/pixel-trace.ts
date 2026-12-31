// The trace underlay: the source picture under the drawing, placed exactly where its
// fit shrinks it to, so its detail can be copied pixel by pixel. It is held in memory only and
// is not part of the kept drawing.
import type { MovingIcon } from "./pixel-gif";
import { placement, type Area, type Fit, type Square } from "./pixel-resample";
import type { SourcePicture } from "./pixel-picture";

export interface Trace {
  readonly image: HTMLCanvasElement;
  readonly area: Area;
  /** 0 to 1. */
  opacity: number;
  shown: boolean;
}

/** What the picture sheet hands the page: the shrunk icon, and whether to trace on a blank board instead. */
export interface PictureChoice {
  px: Uint8ClampedArray;
  trace: Trace;
  name: string;
  blank: boolean;
  /** Set for a moving icon, with its first frame; then there is no trace. */
  moving?: { icon: MovingIcon; first: Uint8ClampedArray };
}

export const TRACE_OPACITY = 0.5;

export function traceOf(src: SourcePicture, fit: Fit, square?: Square): Trace {
  return {
    image: src.image,
    area: placement(src.picture, fit, square),
    opacity: TRACE_OPACITY,
    shown: true,
  };
}
