import { afterEach, describe, expect, it, vi } from "vitest";
import { decodeMediaList, forgetKeeping, keepFile, keptType } from "./studio-media";

const item = {
  id: 7,
  kind: "audio",
  name: "song.mp3",
  content_type: "audio/mpeg",
  bytes: 42,
  created_at: 1,
  used_at: 2,
  url: "/api/v1/studio/media/7/file",
};
const list = (enabled: boolean) => ({
  available: true,
  enabled,
  limit_bytes: 0,
  used_bytes: 42,
  items: [item],
});

describe("Studio files", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
    forgetKeeping();
  });

  it("decodes the list and refuses a file address from elsewhere", () => {
    expect(decodeMediaList(list(true)).items[0]?.name).toBe("song.mp3");
    expect(() =>
      decodeMediaList({ ...list(true), items: [{ ...item, url: "https://evil.example/x" }] }),
    ).toThrow();
    expect(() =>
      decodeMediaList({ ...list(true), items: [{ ...item, kind: "script" }] }),
    ).toThrow();
  });

  it("keeps a file only when Studio files are on, and sends it as it is", async () => {
    const sent: { url: string; type: string }[] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn(async (url: string, init?: RequestInit) => {
        if (init?.method === "POST") {
          sent.push({ url, type: new Headers(init.headers).get("Content-Type") ?? "" });
          return new Response(JSON.stringify(item), { status: 200 });
        }
        return new Response(JSON.stringify(list(true)), { status: 200 });
      }),
    );
    expect(await keepFile(new Blob(["x"], { type: "audio/mpeg" }), "audio", "song.mp3")).toBe(true);
    expect(sent).toEqual([
      { url: "/api/v1/studio/media?kind=audio&name=song.mp3", type: "audio/mpeg" },
    ]);
  });

  it("keeps nothing when off, without asking again", async () => {
    const calls = vi.fn(async () => new Response(JSON.stringify(list(false)), { status: 200 }));
    vi.stubGlobal("fetch", calls);
    expect(await keepFile(new Blob(["x"]), "picture", "a.png")).toBe(false);
    expect(await keepFile(new Blob(["x"]), "picture", "b.png")).toBe(false);
    expect(calls).toHaveBeenCalledTimes(1);
  });
});

// What the server takes for audio is a short list (internal/media), and a book file's own
// type is not on it: Safari calls an .m4b "audio/x-m4b" and some phones give it no type.
describe("the type a file is kept under", () => {
  it("goes by an audio file's ending where Studio knows it", () => {
    expect(keptType("audio", "Our Book.m4b", "audio/x-m4b")).toBe("audio/mp4");
    expect(keptType("audio", "Our Book.M4B", "")).toBe("audio/mp4");
    expect(keptType("audio", "song.mp3", "audio/mpeg")).toBe("audio/mpeg");
  });

  it("keeps the browser's own type for anything else", () => {
    expect(keptType("audio", "memo.webm", "audio/webm")).toBe("audio/webm");
    expect(keptType("audio", "mystery", "")).toBe("application/octet-stream");
    // A picture is never typed by its ending.
    expect(keptType("picture", "photo.mp3", "image/png")).toBe("image/png");
    expect(keptType("cover", "cover", "")).toBe("application/octet-stream");
  });
});
