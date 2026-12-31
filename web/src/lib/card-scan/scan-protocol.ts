import type { Look } from "./follow";
import type { Moved } from "./motion";
import type { Picture } from "./picture";
import type { Crop, Point } from "./photo";
import type { StoredCover } from "./print-store";

// Messages between the scanner page and its matching worker.
export type ScanJob =
  // Load fingerprints kept on this device; the reply lists the covers still to read.
  | { type: "restore"; covers: { key: string; ids: string[] }[] }
  // Describe one cover picture. With a key it is also kept on this device.
  | { type: "reference"; key?: string; ids: string[]; image: ImageData; sizes?: 1 | 2 }
  // Every cover has been sent: build the index and forget covers no longer listed.
  | { type: "finish"; keep?: string[] }
  // Search one photo or camera frame. A live search also returns the fingerprints
  // of the covers it found, once each, so the follower can keep hold of them.
  // A camera frame comes as a picture and is searched at `size` pixels on its longer edge.
  | {
      type: "photo";
      id: number;
      image?: ImageData;
      picture?: Picture;
      size?: number;
      live?: boolean;
    };

export interface CoverExport {
  key: string;
  cover: StoredCover;
  weights: Float32Array | undefined;
}
export interface SearchStats {
  width: number;
  height: number;
  points: number;
  // Time spent reading the frame's pixels, describing its points, and matching and placing covers.
  pixelsMs: number;
  featuresMs: number;
  matchMs: number;
}
export interface Found {
  type: "found";
  id: number;
  faces: Crop[];
  ms: number;
  stats: SearchStats;
  covers: CoverExport[];
}
export type ScanReply =
  | { type: "restored"; missing: string[] }
  | { type: "added"; key: string }
  | { type: "ready"; cards: number }
  | Found
  | { type: "failed"; job: ScanJob["type"]; id?: number };

// Messages between the live view and the worker that follows cards between searches.
export type FollowJob =
  | { type: "track"; key: string; cover: StoredCover; weights: Float32Array | undefined }
  | { type: "drop"; key: string }
  // `wide` asks for a larger window: the card was just missed, or its place is out of date.
  // `placed` comes back with the answer, so it can be matched to the outline it was measured from.
  | {
      type: "frame";
      id: number;
      picture: Picture;
      tracks: { key: string; corners: Point[]; wide: boolean; placed: number }[];
    };
export interface FollowReply {
  type: "followed";
  id: number;
  ms: number;
  tracks: { key: string; placed: number; look: Look }[];
}

// Messages between the live view and the worker that measures the camera's motion.
export interface MotionJob {
  type: "frame";
  frame: number;
  picture: Picture;
}
// How the motion worker read the frame (motion-worker.ts), with frame timings.
export type ReadPath = "gpu" | "planes";
export interface MotionReply extends Moved {
  type: "moved";
  frame: number;
  ms: number;
  path: ReadPath;
  readMs: number;
  flowMs: number;
  format: string;
}
