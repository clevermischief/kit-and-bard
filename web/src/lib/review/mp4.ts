// A whole MP4 for one H.264 video track, with its index at the front ("fast start"). Social
// apps read a file's length from that index: the browser recorder's pieces (fragmented MP4,
// length 0) kept only the first few seconds in WhatsApp.

export interface Sample {
  data: Uint8Array;
  key: boolean;
  time: number;
} // time: microseconds, in show order
export interface Track {
  width: number;
  height: number;
  fps: number;
  avcC: Uint8Array;
  samples: Sample[];
}

const TICKS = 1000; // a frame is TICKS long in the track's timescale, fps * TICKS

function box(type: string, ...parts: Uint8Array[]): Uint8Array {
  const size = 8 + parts.reduce((sum, part) => sum + part.length, 0),
    out = new Uint8Array(size);
  new DataView(out.buffer).setUint32(0, size);
  for (let i = 0; i < 4; i++) out[4 + i] = type.charCodeAt(i);
  let at = 8;
  for (const part of parts) {
    out.set(part, at);
    at += part.length;
  }
  return out;
}

function full(type: string, version: number, flags: number, ...parts: Uint8Array[]): Uint8Array {
  return box(type, u32((version << 24) | flags), ...parts);
}

function words(bits: 8 | 16 | 32, values: number[]): Uint8Array {
  const out = new Uint8Array((values.length * bits) / 8),
    view = new DataView(out.buffer);
  values.forEach((value, i) => {
    if (bits === 8) view.setUint8(i, value);
    else if (bits === 16) view.setUint16(i * 2, value);
    else view.setUint32(i * 4, value >>> 0);
  });
  return out;
}
const u32 = (...values: number[]) => words(32, values),
  u16 = (...values: number[]) => words(16, values),
  zeros = (n: number) => new Uint8Array(n);
const text = (value: string) => new TextEncoder().encode(value);
const MATRIX = u32(0x10000, 0, 0, 0, 0x10000, 0, 0, 0, 0x40000000);

/** Each sample's place: decode order is the order given, show order is by time. */
function timing(track: Track): { offsets: number[]; shift: number } {
  const frame = 1e6 / track.fps;
  const offsets = track.samples.map(
    (sample, i) => Math.round(sample.time / frame) * TICKS - i * TICKS,
  );
  const shift = Math.max(0, -Math.min(0, ...offsets));
  return { offsets: offsets.map((offset) => offset + shift), shift };
}

function runs(values: number[]): number[] {
  const out: [number, number][] = [];
  for (const value of values) {
    const last = out.at(-1);
    if (last && last[1] === value) last[0] += 1;
    else out.push([1, value]);
  }
  return out.flat();
}

function sampleTable(track: Track, offsets: number[], mdatStart: number): Uint8Array {
  const { width, height, samples } = track;
  const avc1 = box(
    "avc1",
    zeros(6),
    u16(1),
    zeros(16),
    u16(width, height),
    u32(0x480000, 0x480000, 0),
    u16(1),
    zeros(32),
    u16(0x18, 0xffff),
    box("avcC", track.avcC),
  );
  const keys = samples.flatMap((sample, i) => (sample.key ? [i + 1] : []));
  const ctts = offsets.some(Boolean)
    ? [full("ctts", 0, 0, u32(runs(offsets).length / 2, ...runs(offsets)))]
    : [];
  return box(
    "stbl",
    full("stsd", 0, 0, u32(1), avc1),
    full("stts", 0, 0, u32(1, samples.length, TICKS)),
    ...ctts,
    full("stss", 0, 0, u32(keys.length, ...keys)),
    full("stsc", 0, 0, u32(1, 1, samples.length, 1)),
    full("stsz", 0, 0, u32(0, samples.length, ...samples.map((sample) => sample.data.length))),
    full("stco", 0, 0, u32(1, mdatStart)),
  );
}

function movie(track: Track, mdatStart: number): Uint8Array {
  const { offsets, shift } = timing(track),
    scale = track.fps * TICKS,
    length = track.samples.length * TICKS;
  const ms = Math.round((length / scale) * 1000);
  const edit = shift ? [box("edts", full("elst", 0, 0, u32(1, ms, shift, 0x10000)))] : [];
  return box(
    "moov",
    full(
      "mvhd",
      0,
      0,
      u32(0, 0, 1000, ms, 0x10000),
      u16(0x100, 0),
      zeros(8),
      MATRIX,
      zeros(24),
      u32(2),
    ),
    box(
      "trak",
      full(
        "tkhd",
        0,
        3,
        u32(0, 0, 1, 0, ms),
        zeros(8),
        u16(0, 0, 0, 0),
        MATRIX,
        u32(track.width * 0x10000, track.height * 0x10000),
      ),
      ...edit,
      box(
        "mdia",
        full("mdhd", 0, 0, u32(0, 0, scale, length), u16(0x55c4, 0)),
        full("hdlr", 0, 0, u32(0), text("vide"), zeros(12), text("VideoHandler\0")),
        box(
          "minf",
          full("vmhd", 0, 1, zeros(8)),
          box("dinf", full("dref", 0, 0, u32(1), full("url ", 0, 1))),
          sampleTable(track, offsets, mdatStart),
        ),
      ),
    ),
  );
}

/** The file's bytes: the header, the index, then the frames. */
export function mp4(track: Track): Uint8Array<ArrayBuffer> {
  if (!track.samples.length || !track.samples[0]?.key) throw new Error("video_failed");
  const ftyp = box("ftyp", text("isom"), u32(512), text("isomiso2avc1mp41"));
  const frames = track.samples.reduce((sum, sample) => sum + sample.data.length, 0);
  // The index holds where the frames start, and its own size does not depend on that number.
  const index = movie(track, 0),
    start = ftyp.length + index.length + 8;
  const parts = [
    ftyp,
    movie(track, start),
    u32(8 + frames),
    text("mdat"),
    ...track.samples.map((sample) => sample.data),
  ];
  const out = new Uint8Array(parts.reduce((sum, part) => sum + part.length, 0));
  let at = 0;
  for (const part of parts) {
    out.set(part, at);
    at += part.length;
  }
  return out;
}
