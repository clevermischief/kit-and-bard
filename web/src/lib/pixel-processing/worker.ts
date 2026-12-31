import { compare, type Conversion, type Settings } from "./convert";
import type { Picture } from "../pixel-resample";

export interface Work {
  picture: Picture;
  mask: Uint8Array;
  settings: Settings;
}
export type Result = { ok: true; conversion: Conversion; ms: number } | { ok: false };

self.onmessage = (event: MessageEvent<Work>) => {
  const start = performance.now();
  let result: Result;
  try {
    const { picture, mask, settings } = event.data;
    result = {
      ok: true,
      conversion: compare(picture, mask, settings),
      ms: performance.now() - start,
    };
  } catch {
    result = { ok: false };
  }
  self.postMessage(result);
};
