import { afterEach, describe, expect, it, vi } from "vitest";
import { AddressError, expand, fromAddress, isZip, readZip } from "./picked";

interface Entry {
  path: string;
  data: Uint8Array;
  deflate?: boolean;
  encrypted?: boolean;
}

async function packed(data: Uint8Array): Promise<Uint8Array> {
  const stream = new Blob([data as BlobPart])
    .stream()
    .pipeThrough(new CompressionStream("deflate-raw"));
  return new Uint8Array(await new Response(stream).arrayBuffer());
}

// zipOf writes a minimal zip: local headers, then the central directory and its end record.
async function zipOf(entries: Entry[]): Promise<Blob> {
  const parts: Uint8Array[] = [],
    directory: Uint8Array[] = [];
  let offset = 0;
  for (const e of entries) {
    const name = new TextEncoder().encode(e.path);
    const body = e.deflate ? await packed(e.data) : e.data;
    const local = new DataView(new ArrayBuffer(30));
    local.setUint32(0, 0x04034b50, true);
    local.setUint16(6, e.encrypted ? 1 : 0, true);
    local.setUint16(8, e.deflate ? 8 : 0, true);
    local.setUint32(18, body.length, true);
    local.setUint32(22, e.data.length, true);
    local.setUint16(26, name.length, true);
    const central = new DataView(new ArrayBuffer(46));
    central.setUint32(0, 0x02014b50, true);
    central.setUint16(8, e.encrypted ? 1 : 0, true);
    central.setUint16(10, e.deflate ? 8 : 0, true);
    central.setUint32(20, body.length, true);
    central.setUint32(24, e.data.length, true);
    central.setUint16(28, name.length, true);
    central.setUint32(42, offset, true);
    parts.push(new Uint8Array(local.buffer), name, body);
    directory.push(new Uint8Array(central.buffer), name);
    offset += 30 + name.length + body.length;
  }
  const size = directory.reduce((n, p) => n + p.length, 0);
  const end = new DataView(new ArrayBuffer(22));
  end.setUint32(0, 0x06054b50, true);
  end.setUint16(8, entries.length, true);
  end.setUint16(10, entries.length, true);
  end.setUint32(12, size, true);
  end.setUint32(16, offset, true);
  return new Blob([...parts, ...directory, new Uint8Array(end.buffer)] as BlobPart[], {
    type: "application/zip",
  });
}

const bytes = (text: string): Uint8Array<ArrayBuffer> => new TextEncoder().encode(text);

describe("picked files", () => {
  it("lists the audio in a zip in name order and unpacks it on demand", async () => {
    const zip = await zipOf([
      { path: "Book/10 End.mp3", data: bytes("end"), deflate: true },
      { path: "Book/", data: new Uint8Array() },
      { path: "Book/2 Middle.m4a", data: bytes("middle middle middle") },
      { path: "Book/cover.jpg", data: bytes("jpeg") },
      { path: "__MACOSX/Book/._2 Middle.m4a", data: bytes("fork") },
      { path: "Book/.hidden.mp3", data: bytes("x") },
      { path: "Book/secret.mp3", data: bytes("x"), encrypted: true },
    ]);
    const inside = await readZip(zip);
    expect(inside.map((p) => p.name)).toEqual(["2 Middle.m4a", "10 End.mp3"]);
    expect(inside[0]?.type).toBe("audio/mp4");
    expect(inside[1]?.size).toBe(3);
    const end = await inside[1]?.open();
    expect(await end?.text()).toBe("end");
    expect(end?.type).toBe("audio/mpeg");
    expect(await (await inside[0]?.open())?.text()).toBe("middle middle middle");
  });

  it("expands zips among plain files and refuses unreadable or empty ones", async () => {
    const audio = new File([bytes("a")], "1 Intro.mp3", { type: "audio/mpeg" });
    const album = new File(
      [await zipOf([{ path: "Song.mp3", data: bytes("song") }])],
      "Album.zip",
      { type: "application/zip" },
    );
    const broken = new File([bytes("not a zip at all")], "Broken.zip");
    const empty = new File([await zipOf([{ path: "notes.txt", data: bytes("x") }])], "Notes.zip");
    const { picked, refused } = await expand([album, audio, broken, empty]);
    expect(picked.map((p) => p.name)).toEqual(["1 Intro.mp3", "Song.mp3"]);
    expect(refused).toEqual(["Broken.zip", "Notes.zip"]);
    expect(isZip({ name: "x.ZIP", type: "" })).toBe(true);
  });
});

describe("adding from a web address", () => {
  const fetchWith = (reply: () => Promise<Response>) => vi.stubGlobal("fetch", vi.fn(reply));
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("downloads one audio file or the audio in a zip", async () => {
    fetchWith(
      async () =>
        new Response(bytes("tune"), {
          headers: { "Content-Type": "audio/mpeg", "Content-Length": "4" },
        }),
    );
    const one = await fromAddress("https://files.example/music/01%20Song.mp3", 100);
    expect(one.map((p) => [p.name, p.type, p.size])).toEqual([["01 Song.mp3", "audio/mpeg", 4]]);
    expect(await (await one[0]?.open())?.text()).toBe("tune");
    const zip = await zipOf([
      { path: "A/1.mp3", data: bytes("one") },
      { path: "A/2.mp3", data: bytes("two") },
    ]);
    fetchWith(
      async () => new Response(zip, { headers: { "Content-Type": "application/octet-stream" } }),
    );
    expect(
      (await fromAddress("https://files.example/album.zip", 10000)).map((p) => p.name),
    ).toEqual(["1.mp3", "2.mp3"]);
  });

  it("names why an address could not be added", async () => {
    const code = (address: string, max = 100) =>
      fromAddress(address, max).then(
        () => "",
        (e: unknown) => (e instanceof AddressError ? e.message : "other"),
      );
    expect(await code("http://files.example/a.mp3")).toBe("address_invalid");
    expect(await code("https://user:pw@files.example/a.mp3")).toBe("address_invalid");
    fetchWith(() => Promise.reject(new TypeError("Failed to fetch")));
    expect(await code("https://files.example/a.mp3")).toBe("address_blocked");
    fetchWith(async () => new Response("no", { status: 404 }));
    expect(await code("https://files.example/a.mp3")).toBe("address_refused");
    fetchWith(
      async () => new Response("<html></html>", { headers: { "Content-Type": "text/html" } }),
    );
    expect(await code("https://files.example/page")).toBe("address_not_audio");
    fetchWith(
      async () => new Response("<rss/>", { headers: { "Content-Type": "application/rss+xml" } }),
    );
    expect(await code("https://files.example/feed")).toBe("address_not_audio");
    fetchWith(
      async () =>
        new Response(bytes("x".repeat(200)), { headers: { "Content-Type": "audio/mpeg" } }),
    );
    expect(await code("https://files.example/a.mp3")).toBe("address_too_big");
  });
});
