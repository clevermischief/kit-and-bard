import { afterEach, describe, expect, it, vi } from "vitest";
import { BuilderError } from "./builder";
import {
  decodeFetch,
  fetchName,
  fetchOnServer,
  fetchRetryable,
  fetchStreamable,
  serverCanTry,
} from "./web-fetch";

const job = (over: Record<string, unknown> = {}) => ({
  id: "f1a2",
  state: "waiting",
  name: "",
  received: 0,
  total: 0,
  media: 0,
  error: "",
  ...over,
});

const kept = (id: number, kind = "audio") => ({
  id,
  kind,
  url: `/api/v1/studio/media/${id}/file`,
  name: kind === "audio" ? "Our Book.mp3" : "cover.png",
  content_type: kind === "audio" ? "audio/mpeg" : "image/png",
  bytes: 70000,
  created_at: 1,
  used_at: 1,
});

// serve stands in for this server: each request gets the next answer its path has, and the
// last one again after that. It answers what was asked, in order.
function serve(answers: Record<string, unknown[]>): string[] {
  const asked: string[] = [];
  vi.stubGlobal("fetch", (path: string, init?: RequestInit) => {
    const key = `${init?.method ?? "GET"} ${path}`;
    asked.push(init?.body ? `${key} ${String(init.body)}` : key);
    const list = answers[key];
    if (!list) return Promise.resolve(new Response('{"error":"not_scripted"}', { status: 500 }));
    const answer = list.length > 1 ? list.shift() : list[0];
    return Promise.resolve(new Response(JSON.stringify(answer), { status: 200 }));
  });
  return asked;
}

const files = { available: true, enabled: true, limit_bytes: 1, used_bytes: 1 };

describe("a file this server fetches from a web address", () => {
  afterEach(() => vi.unstubAllGlobals());

  it("reads a fetch as the server gives it, and refuses anything else", () => {
    expect(
      decodeFetch(job({ state: "fetching", name: "a.mp3", received: 4096, total: -1 })),
    ).toEqual({
      id: "f1a2",
      state: "fetching",
      name: "a.mp3",
      received: 4096,
      total: -1,
      media: 0,
      error: "",
    });
    for (const bad of [
      job({ state: "done" }),
      job({ id: "../drafts" }),
      job({ received: -1 }),
      job({ total: -2 }),
      job({ media: "12" }),
      null,
    ])
      expect(() => decodeFetch(bad)).toThrow("invalid_response");
  });

  // The browser goes first. The server is asked when the site refused the browser, and for
  // a plain http address, which only the server may ask and only on the home network.
  it("asks the server only for what the browser could not get", () => {
    const https = "https://archive.example/a.mp3";
    expect(serverCanTry("address_blocked", https, true)).toBe(true);
    expect(serverCanTry("address_refused", https, true)).toBe(true);
    expect(serverCanTry("address_invalid", " http://nas.local/a.mp3", true)).toBe(true);
    expect(serverCanTry("address_invalid", "ftp://nas.local/a.mp3", true)).toBe(false);
    expect(serverCanTry("address_invalid", "http://", true)).toBe(false);
    expect(serverCanTry("address_too_big", https, true)).toBe(false);
    expect(serverCanTry("address_not_audio", https, true)).toBe(false);
    expect(serverCanTry("", https, true)).toBe(false);
    expect(serverCanTry("address_blocked", https, false)).toBe(false);
  });

  it("names a fetch by its file once that is known, and by the site alone before", () => {
    const address = "https://archive.example/download/our-book.mp3?token=secret";
    expect(fetchName("Our Book.mp3", address)).toBe("Our Book.mp3");
    expect(fetchName("", address)).toBe("archive.example");
    expect(fetchName("", "not an address")).toBe("not an address");
  });

  it("offers a stream or another try only where either could help", () => {
    // A live stream, and a file its site will not hand over, can still play as a stream.
    expect(["fetch_stream", "fetch_refused"].filter((code) => !fetchStreamable(code))).toEqual([]);
    expect(
      ["fetch_not_audio", "fetch_blocked", "fetch_invalid", "fetch_failed", ""].filter(
        fetchStreamable,
      ),
    ).toEqual([]);
    // Asking again helps when the site, the server or the room for files may have changed.
    const again = [
      "fetch_stalled",
      "fetch_failed",
      "fetch_busy",
      "fetch_unknown",
      "fetch_keep",
      "fetch_cancelled",
      "media_full",
      "request_failed",
    ];
    expect(again.filter((code) => !fetchRetryable(code))).toEqual([]);
    // It cannot help when the address is what was wrong: the answer would be the same.
    expect(
      [
        "fetch_blocked",
        "fetch_invalid",
        "fetch_not_audio",
        "fetch_too_big",
        "fetch_stream",
        "fetch_refused",
        "media_off",
        "fetch_unavailable",
      ].filter(fetchRetryable),
    ).toEqual([]);
  });

  it("follows a fetch until the file is in Your files, and answers that file", async () => {
    const address = "https://archive.example/a.mp3?key=1";
    const asked = serve({
      "POST /api/v1/builder/fetches": [job()],
      "GET /api/v1/builder/fetches/f1a2": [
        job({ state: "fetching", name: "Our Book.mp3", received: 4096, total: 70000 }),
        job({ state: "ready", name: "Our Book.mp3", received: 70000, total: 70000, media: 12 }),
      ],
      "GET /api/v1/studio/media": [{ ...files, items: [kept(3, "picture"), kept(12)] }],
    });
    const seen: string[] = [];
    const item = await fetchOnServer(
      address,
      (j) => seen.push(`${j.state} ${j.received}`),
      undefined,
      1,
    );
    expect(item).toMatchObject({ id: 12, kind: "audio", name: "Our Book.mp3" });
    expect(seen).toEqual(["waiting 0", "fetching 4096", "ready 70000"]);
    expect(asked).toEqual([
      `POST /api/v1/builder/fetches ${JSON.stringify({ address })}`,
      "GET /api/v1/builder/fetches/f1a2",
      "GET /api/v1/builder/fetches/f1a2",
      "GET /api/v1/studio/media",
    ]);
  });

  it("gives the server's reason when the fetch fails", async () => {
    serve({ "POST /api/v1/builder/fetches": [job({ state: "failed", error: "fetch_blocked" })] });
    const failed = fetchOnServer("https://archive.example/a.mp3", () => undefined, undefined, 1);
    await expect(failed).rejects.toMatchObject({ code: "fetch_blocked" });
    await expect(failed).rejects.toBeInstanceOf(BuilderError);
  });

  it("fails when the file is not in Your files after all", async () => {
    serve({
      "POST /api/v1/builder/fetches": [job({ state: "ready", media: 99 })],
      "GET /api/v1/studio/media": [{ ...files, items: [kept(12), kept(99, "picture")] }],
    });
    await expect(
      fetchOnServer("https://archive.example/a.mp3", () => undefined, undefined, 1),
    ).rejects.toMatchObject({ code: "fetch_keep" });
  });

  // Stop is the parent's: the server's fetch is stopped too. Leaving the draft only stops
  // following it, and the file still arrives in Your files.
  it("stops the server's fetch when the parent stops it, and not when the draft closes", async () => {
    for (const [reason, cancelled] of [
      ["stop", true],
      ["leave", false],
    ] as const) {
      const asked = serve({
        "POST /api/v1/builder/fetches": [job()],
        "GET /api/v1/builder/fetches/f1a2": [job({ state: "fetching", received: 10, total: 100 })],
        "POST /api/v1/builder/fetches/f1a2/cancel": [job({ state: "fetching" })],
      });
      const stop = new AbortController();
      const following = fetchOnServer(
        "https://archive.example/a.mp3",
        (j) => {
          if (j.state === "fetching") stop.abort(reason);
        },
        stop.signal,
        1,
      );
      await expect(following).rejects.toMatchObject({ code: "fetch_cancelled" });
      expect(
        asked.some((line) => line.startsWith("POST /api/v1/builder/fetches/f1a2/cancel")),
      ).toBe(cancelled);
      vi.unstubAllGlobals();
    }
  });
});
