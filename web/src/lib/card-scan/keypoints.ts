import { wasmDescribe } from "./wasm";

export interface Anchors {
  x: Float32Array;
  y: Float32Array;
  bits: Uint32Array;
  // Each point's orientation in radians, and how many image pixels one described
  // pixel covers. Together they let a single match say where the whole cover sits.
  angle: Float32Array;
  unit: Float32Array;
  width: number;
  height: number;
}

function join(parts: Anchors[], width: number, height: number): Anchors {
  const merge = <T extends Float32Array | Uint32Array>(
    make: (n: number) => T,
    pick: (a: Anchors) => T,
  ) => {
    const out = make(parts.reduce((n, a) => n + pick(a).length, 0));
    let at = 0;
    for (const a of parts) {
      out.set(pick(a), at);
      at += pick(a).length;
    }
    return out;
  };
  const floats = (n: number) => new Float32Array(n);
  return {
    x: merge(floats, (a) => a.x),
    y: merge(floats, (a) => a.y),
    bits: merge(
      (n) => new Uint32Array(n),
      (a) => a.bits,
    ),
    angle: merge(floats, (a) => a.angle),
    unit: merge(floats, (a) => a.unit),
    width,
    height,
  };
}

// A cover is described with YAPE06 (spatially binned) + TEBLID-256 in WASM
// at full size and at 0.6 of it, so distant cards still match.
export function referencePoints(image: ImageData, sizes: 1 | 2 = 2): Anchors {
  const front = wasmDescribe(image.data, {
    width: image.width,
    height: image.height,
    dw: image.width,
    dh: image.height,
    limit: 260,
    unit: 1,
    cell: 32,
  });
  if (sizes === 1) return front;
  const dw = Math.round(image.width * 0.6);
  const dh = Math.round(image.height * 0.6);
  if (dw < 42 || dh < 42) return front;
  const small = wasmDescribe(image.data, {
    width: image.width,
    height: image.height,
    dw,
    dh,
    limit: 182,
    unit: image.width / dw,
    cell: 24,
  });
  return join([front, small], image.width, image.height);
}

// A small window around a card that is already being followed.
export function windowPoints(image: ImageData, wide = false): Anchors[] {
  const share = wide ? 2 : 1;
  const levels = [
    wasmDescribe(image.data, {
      width: image.width,
      height: image.height,
      dw: image.width,
      dh: image.height,
      limit: 420 * share,
      unit: 1,
      cell: 32,
    }),
  ];
  const dw = Math.round(image.width * 0.6);
  const dh = Math.round(image.height * 0.6);
  if (dw < 42 || dh < 42) return levels;
  levels.push(
    wasmDescribe(image.data, {
      width: image.width,
      height: image.height,
      dw,
      dh,
      limit: 260 * share,
      unit: image.width / dw,
      cell: 24,
    }),
  );
  return levels;
}

// 6-level pyramid for unit tests and non-WASM callers; geometry-worker uses wasmLocate directly.
export function scenePoints(image: ImageData): Anchors[] {
  const levels: Anchors[] = [];
  const maxDim = Math.max(image.width, image.height);
  for (const size of [1180, 900, 685, 520, 395, 300]) {
    const scale = size / maxDim;
    if (scale > 1) continue;
    const dw = Math.round(image.width * scale);
    const dh = Math.round(image.height * scale);
    if (dw < 42 || dh < 42) continue;
    levels.push(
      wasmDescribe(image.data, {
        width: image.width,
        height: image.height,
        dw,
        dh,
        limit: Math.min(2000, Math.round((dw * dh) / 125)),
        unit: 1 / scale,
        cell: 48,
      }),
    );
  }
  return levels;
}
