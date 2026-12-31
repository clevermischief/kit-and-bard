import type { Placement } from "./placements";
import type { Crop, Point } from "./photo";
import { WASM_BASE64 } from "./wasm-bytes.gen";

interface ScanExports {
  memory: WebAssembly.Memory;
  alloc(len: number): number;
  dealloc(ptr: number, len: number): void;
  result_ptr(): number;
  result_len(): number;
  last_points(): number;
  describe_rgba(
    ptr: number,
    w: number,
    h: number,
    dw: number,
    dh: number,
    limit: number,
    unit: number,
    cell: number,
  ): number;
  index_clear(): void;
  index_add_packed(
    w: number,
    h: number,
    n: number,
    x: number,
    y: number,
    a: number,
    u: number,
    bits: number,
  ): number;
  index_build(): void;
  locate_rgba(ptr: number, w: number, h: number): number;
  fast9_gray(ptr: number, w: number, h: number, border: number, thresh: number): number;
  optical_flow_lk(
    prev: number,
    curr: number,
    w: number,
    h: number,
    pxy: number,
    nxy: number,
    status: number,
    n: number,
    win: number,
    iter: number,
  ): void;
}

export interface PackedAnchors {
  x: Float32Array;
  y: Float32Array;
  bits: Uint32Array;
  angle: Float32Array;
  unit: Float32Array;
  width: number;
  height: number;
}

export interface RawPlacement extends Placement {
  cover: number;
}

let cached: ScanExports | undefined;

function decodeBase64(b64: string): Uint8Array<ArrayBuffer> {
  const bin = atob(b64);
  const bytes = new Uint8Array(new ArrayBuffer(bin.length));
  for (let i = 0; i < bin.length; i++) bytes[i] = bin.charCodeAt(i);
  return bytes;
}

function mod(): ScanExports {
  if (!cached) {
    const instance = new WebAssembly.Instance(
      new WebAssembly.Module(decodeBase64(WASM_BASE64)),
      {},
    );
    cached = instance.exports as unknown as ScanExports;
  }
  return cached;
}

function putBytes(w: ScanExports, src: Uint8Array | Uint8ClampedArray): number {
  const ptr = w.alloc(src.byteLength);
  new Uint8Array(w.memory.buffer, ptr, src.byteLength).set(src);
  return ptr;
}

function putF32(w: ScanExports, src: Float32Array): number {
  const ptr = w.alloc(src.byteLength);
  new Float32Array(w.memory.buffer, ptr, src.length).set(src);
  return ptr;
}

function putU32(w: ScanExports, src: Uint32Array): number {
  const ptr = w.alloc(src.byteLength);
  new Uint32Array(w.memory.buffer, ptr, src.length).set(src);
  return ptr;
}

export interface DescribeOpts {
  width: number;
  height: number;
  dw: number;
  dh: number;
  limit: number;
  unit: number;
  cell: number;
}

export function wasmDescribe(
  rgba: Uint8ClampedArray | Uint8Array,
  opts: DescribeOpts,
): PackedAnchors {
  const w = mod();
  const ptr = putBytes(w, rgba);
  const n = w.describe_rgba(
    ptr,
    opts.width,
    opts.height,
    opts.dw,
    opts.dh,
    opts.limit,
    opts.unit,
    opts.cell,
  );
  w.dealloc(ptr, rgba.byteLength);
  const rptr = w.result_ptr();
  const f32 = new Float32Array(w.memory.buffer, rptr, n * 12);
  const u32 = new Uint32Array(w.memory.buffer, rptr, n * 12);
  const x = new Float32Array(n);
  const y = new Float32Array(n);
  const angle = new Float32Array(n);
  const unit = new Float32Array(n);
  const bits = new Uint32Array(n * 8);
  for (let i = 0; i < n; i++) {
    const b = i * 12;
    x[i] = f32[b] ?? 0;
    y[i] = f32[b + 1] ?? 0;
    angle[i] = f32[b + 2] ?? 0;
    unit[i] = f32[b + 3] ?? 0;
    bits.set(u32.subarray(b + 4, b + 12), i * 8);
  }
  return {
    x,
    y,
    bits,
    angle,
    unit,
    width: Math.round(opts.dw * opts.unit),
    height: Math.round(opts.dh * opts.unit),
  };
}

export function wasmIndexClear(): void {
  mod().index_clear();
}

export function wasmIndexAdd(anchors: PackedAnchors): number {
  const w = mod();
  const n = anchors.x.length;
  const px = putF32(w, anchors.x);
  const py = putF32(w, anchors.y);
  const pa = putF32(w, anchors.angle);
  const pu = putF32(w, anchors.unit);
  const pb = putU32(w, anchors.bits);
  const cid = w.index_add_packed(anchors.width, anchors.height, n, px, py, pa, pu, pb);
  w.dealloc(px, anchors.x.byteLength);
  w.dealloc(py, anchors.y.byteLength);
  w.dealloc(pa, anchors.angle.byteLength);
  w.dealloc(pu, anchors.unit.byteLength);
  w.dealloc(pb, anchors.bits.byteLength);
  return cid;
}

export function wasmIndexBuild(): void {
  mod().index_build();
}

function readQuad(f32: Float32Array, at: number): Point[] {
  return [
    { x: f32[at] ?? 0, y: f32[at + 1] ?? 0 },
    { x: f32[at + 2] ?? 0, y: f32[at + 3] ?? 0 },
    { x: f32[at + 4] ?? 0, y: f32[at + 5] ?? 0 },
    { x: f32[at + 6] ?? 0, y: f32[at + 7] ?? 0 },
  ];
}

function cropOf(corners: Point[]): Crop {
  const xs = corners.map((p) => p.x);
  const ys = corners.map((p) => p.y);
  return {
    left: Math.max(0, Math.min(...xs)),
    top: Math.max(0, Math.min(...ys)),
    right: Math.min(100, Math.max(...xs)),
    bottom: Math.min(100, Math.max(...ys)),
    corners,
  };
}

export function wasmLocate(
  rgba: Uint8ClampedArray | Uint8Array,
  width: number,
  height: number,
): { places: RawPlacement[]; points: number } {
  const w = mod();
  const ptr = putBytes(w, rgba);
  const n = w.locate_rgba(ptr, width, height);
  w.dealloc(ptr, rgba.byteLength);
  const points = w.last_points();
  const rptr = w.result_ptr();
  const u32 = new Uint32Array(w.memory.buffer, rptr, n * 19);
  const f32 = new Float32Array(w.memory.buffer, rptr, n * 19);
  const places: RawPlacement[] = [];
  for (let i = 0; i < n; i++) {
    const b = i * 19;
    const corners = readQuad(f32, b + 3);
    const hasTilted = (u32[b + 2] ?? 0) !== 0;
    places.push({
      cover: u32[b] ?? 0,
      inliers: u32[b + 1] ?? 0,
      crop: cropOf(corners),
      ...(hasTilted ? { tilted: readQuad(f32, b + 11) } : {}),
    });
  }
  return { places, points };
}

export function wasmFast9(
  gray: Uint8Array,
  width: number,
  height: number,
  border: number,
  thresh = 20,
): Uint32Array {
  const w = mod();
  const ptr = putBytes(w, gray);
  const n = w.fast9_gray(ptr, width, height, border, thresh);
  w.dealloc(ptr, gray.byteLength);
  return new Uint32Array(w.memory.buffer, w.result_ptr(), n * 3).slice();
}

export interface FlowOpts {
  prev: Uint8Array;
  curr: Uint8Array;
  width: number;
  height: number;
  prevXY: Float32Array;
  count: number;
  winSize: number;
  maxIter: number;
}

export function wasmOpticalFlow(opts: FlowOpts, nextXY: Float32Array, status: Uint8Array): void {
  if (!opts.count) return;
  const w = mod();
  const pp = putBytes(w, opts.prev);
  const pc = putBytes(w, opts.curr);
  const pxy = putF32(w, opts.prevXY.subarray(0, opts.count * 2));
  const nBytes = opts.count * 8;
  const nxy = w.alloc(nBytes);
  const st = w.alloc(opts.count);
  w.optical_flow_lk(
    pp,
    pc,
    opts.width,
    opts.height,
    pxy,
    nxy,
    st,
    opts.count,
    opts.winSize,
    opts.maxIter,
  );
  nextXY.set(new Float32Array(w.memory.buffer, nxy, opts.count * 2));
  status.set(new Uint8Array(w.memory.buffer, st, opts.count));
  w.dealloc(pp, opts.prev.byteLength);
  w.dealloc(pc, opts.curr.byteLength);
  w.dealloc(pxy, nBytes);
  w.dealloc(nxy, nBytes);
  w.dealloc(st, opts.count);
}
