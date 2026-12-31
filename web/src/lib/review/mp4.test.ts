import { describe, expect, it, vi } from "vitest";
import { mp4, type Sample } from "./mp4";
import { bestPlan, bitrate, plans } from "./video";

function boxes(
  bytes: Uint8Array,
  from = 0,
  to = bytes.length,
): { type: string; at: number; size: number }[] {
  const view = new DataView(bytes.buffer, bytes.byteOffset),
    out = [];
  for (let at = from; at < to;) {
    const size = view.getUint32(at),
      type = String.fromCharCode(...bytes.slice(at + 4, at + 8));
    out.push({ type, at, size });
    at += size;
  }
  return out;
}
function find(bytes: Uint8Array, path: string[]): { at: number; size: number } {
  let from = 0,
    to = bytes.length;
  for (const [i, type] of path.entries()) {
    const found = boxes(bytes, from, to).find((each) => each.type === type);
    if (!found) throw new Error(`no ${path.slice(0, i + 1).join("/")}`);
    const skip = ["stsd"].includes(type) ? 16 : type === "avc1" ? 86 : 8;
    if (i === path.length - 1) return found;
    from = found.at + skip;
    to = found.at + found.size;
  }
  throw new Error("empty path");
}

const frames = (count: number, order = (i: number) => i): Sample[] =>
  Array.from({ length: count }, (_, i) => ({
    data: new Uint8Array([i, i, i]),
    key: i % 30 === 0,
    time: Math.round((order(i) * 1e6) / 30),
  }));

describe("the MP4 file", () => {
  it("is one whole file with its index first and its full length in the header", () => {
    const file = mp4({
      width: 1080,
      height: 1920,
      fps: 30,
      avcC: new Uint8Array([1, 100, 0, 40]),
      samples: frames(365),
    });
    expect(boxes(file).map((each) => each.type)).toEqual(["ftyp", "moov", "mdat"]);
    const view = new DataView(file.buffer),
      mvhd = find(file, ["moov", "mvhd"]);
    expect(view.getUint32(mvhd.at + 20)).toBe(1000);
    expect(view.getUint32(mvhd.at + 24)).toBe(12167); // 365 frames at 30 a second
    const stss = find(file, ["moov", "trak", "mdia", "minf", "stbl", "stss"]);
    expect(view.getUint32(stss.at + 12)).toBe(13); // a key frame each second
    const stco = find(file, ["moov", "trak", "mdia", "minf", "stbl", "stco"]),
      mdat = find(file, ["mdat"]);
    expect(view.getUint32(stco.at + 16)).toBe(mdat.at + 8);
    expect(file[mdat.at + 8 + 3 * 7]).toBe(7); // the eighth frame where the index says
    expect(() => find(file, ["moov", "trak", "edts"])).toThrow();
  });

  it("keeps frames shown out of decode order in time", () => {
    const order = (i: number) => (i === 0 ? 0 : i % 2 ? i + 1 : i - 1); // B-frames: 0 2 1 4 3
    const file = mp4({
      width: 720,
      height: 1280,
      fps: 30,
      avcC: new Uint8Array([1]),
      samples: frames(5, order),
    });
    expect(() => find(file, ["moov", "trak", "mdia", "minf", "stbl", "ctts"])).not.toThrow();
  });

  it("refuses a file that does not start on a key frame", () => {
    expect(() =>
      mp4({
        width: 2,
        height: 2,
        fps: 30,
        avcC: new Uint8Array([1]),
        samples: [{ data: new Uint8Array([1]), key: false, time: 0 }],
      }),
    ).toThrow();
  });
});

describe("the video size", () => {
  it("declines an unsupported requested width even when another size works", async () => {
    vi.stubGlobal("VideoFrame", vi.fn());
    vi.stubGlobal("VideoEncoder", {
      isConfigSupported: async ({ width }: VideoEncoderConfig) => ({ supported: width === 720 }),
    });
    try {
      expect(await bestPlan("story", 2160)).toBeNull();
      expect(await bestPlan("post", 1080)).toBeNull();
      expect(await bestPlan("square", 720)).toMatchObject({ width: 720, height: 720 });
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it("tries the largest first, with even sides, for every shape", () => {
    for (const shape of ["story", "post", "square"] as const) {
      const sizes = plans(shape).map((plan) => [plan.width, plan.height]);
      expect(sizes[0]?.[0]).toBe(2160);
      expect(sizes.every(([w = 1, h = 1]) => w % 2 === 0 && h % 2 === 0)).toBe(true);
    }
    expect(plans("story")[2]).toMatchObject({ width: 1080, height: 1920 });
    expect(bitrate(1080, 1920)).toBe(7_464_960);
  });
});
