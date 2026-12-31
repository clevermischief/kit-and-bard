import { afterEach, describe, expect, it, vi } from "vitest";
import type { Item } from "./api/types.gen";
import { DraftListen, listenSource } from "./builder-listen.svelte";
import type { Row } from "./builder-tracks";
import type { Picked } from "./picked";

let nextKey = 1;
function row(item: Item, own?: Picked): Row {
  const made: Row = {
    key: nextKey++,
    item,
    progress: null,
    failure: "",
    check: null,
    checking: false,
    webCheck: null,
    tracks: [],
  };
  if (own) made.own = own;
  return made;
}

const audio = (sha256: string) => ({
  sha256,
  format: "opus",
  channels: "mono",
  duration: 60,
  file_size: 10,
  loudnorm: false,
});
const kept = { tracks: 1, seconds: 60, bytes: 10 };
const file = (text = "sound"): Picked => ({
  name: "one.mp3",
  size: text.length,
  type: "audio/mpeg",
  open: () => Promise.resolve(new Blob([text], { type: "audio/mpeg" })),
});

interface Call {
  path: string;
  body: unknown;
}
// answer stubs the server: each call is recorded and answered by reply.
function answer(reply: (call: Call) => { status: number; body: unknown }): Call[] {
  const calls: Call[] = [];
  vi.stubGlobal("fetch", (path: string, init: { body: string }) => {
    const call = { path, body: JSON.parse(init.body) as unknown };
    calls.push(call);
    const { status, body } = reply(call);
    return Promise.resolve(new Response(JSON.stringify(body), { status }));
  });
  return calls;
}

afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe("what Listen plays for a row", () => {
  it("prefers the parent's own file, then Yoto's copy", () => {
    expect(listenSource(row({ title: "One" }, file()))).toBe("file");
    expect(listenSource(row({ title: "One", audio: audio("a") }, file()))).toBe("file");
    expect(listenSource(row({ title: "One", audio: audio("a") }))).toBe("yoto");
  });

  it("plays nothing for a stream, a chapter of tracks or a chapter with no audio", () => {
    expect(
      listenSource(row({ title: "Radio", stream: { url: "https://radio.example/live" } })),
    ).toBe("");
    const chapter = row({ title: "Many", tracks: [{ title: "a", audio: audio("a") }] });
    chapter.tracks = [row({ title: "a", audio: audio("a") })];
    expect(listenSource(chapter)).toBe("");
    expect(listenSource(row({ title: "Empty" }))).toBe("");
    expect(listenSource(row({ title: "Sending", upload: "up_1" }))).toBe("");
  });

  it("plays what an edited card already has, only with the card and both keys", () => {
    const chapter = row({ title: "Kept", chapter: "02", track: "t1", kept });
    expect(listenSource(chapter, undefined, "cardA")).toBe("card");
    expect(listenSource(chapter)).toBe(""); // no card: a new card's draft
    expect(listenSource(row({ title: "Kept", chapter: "02", kept }), undefined, "cardA")).toBe("");
    // A track of an edited chapter carries its own key and takes the chapter's.
    const parent = row({ title: "Chapter", chapter: "03" });
    const track = row({ title: "Part", key: "t7", kept } as Item);
    expect(listenSource(track, parent, "cardA")).toBe("card");
    expect(listenSource(track, undefined, "cardA")).toBe("");
  });
});

describe("Listen in a draft", () => {
  it("plays the parent's own file and gives its address back when stopped", async () => {
    const revoked = vi.spyOn(URL, "revokeObjectURL");
    const listen = new DraftListen({ editing: "", chapterOf: () => undefined });
    const one = row({ title: "One", audio: audio("a") }, file());
    await listen.toggle(one);
    expect(listen).toMatchObject({ key: one.key, source: "file", state: "playing" });
    expect(listen.url.startsWith("blob:")).toBe(true);
    const url = listen.url;
    await listen.toggle(one); // the same row again stops it
    expect(listen).toMatchObject({ key: 0, url: "", state: "" });
    expect(revoked).toHaveBeenCalledWith(url);
  });

  it("asks for Yoto's copy by the row's own reference", async () => {
    const calls = answer(() => ({ status: 200, body: { url: "https://media.example/two?sig=x" } }));
    const listen = new DraftListen({ editing: "", chapterOf: () => undefined });
    row({ title: "One", audio: audio("sha_one") });
    const two = row({ title: "Two", audio: audio("sha_two") });
    await listen.toggle(two);
    expect(calls).toEqual([{ path: "/api/v1/builder/audio/listen", body: { sha256: "sha_two" } }]);
    expect(listen).toMatchObject({
      key: two.key,
      source: "yoto",
      state: "playing",
      url: "https://media.example/two?sig=x",
    });
  });

  it("says audio on no card can be heard later, and tells that from a failure", async () => {
    const listen = new DraftListen({ editing: "", chapterOf: () => undefined });
    const one = row({ title: "One", audio: audio("a") });
    answer(() => ({ status: 404, body: { error: "track_not_found" } }));
    await listen.toggle(one);
    expect(listen).toMatchObject({ key: one.key, state: "later", url: "" });
    answer(() => ({ status: 503, body: { error: "builder_unavailable" } }));
    await listen.toggle(one); // asking again after "later" asks, it does not stop
    expect(listen.state).toBe("failed");
    answer(() => ({ status: 200, body: { url: "http://media.example/plain" } }));
    await listen.toggle(one);
    expect(listen).toMatchObject({ state: "failed", url: "" }); // only an https address is played
  });

  it("asks the edited card for the row's own chapter and track", async () => {
    const calls = answer(() => ({
      status: 200,
      body: { url: "https://media.example/kept?sig=x" },
    }));
    const parent = row({ title: "Chapter three", chapter: "03" });
    const track = row({ title: "Part", key: "t7", kept } as Item);
    const listen = new DraftListen({
      editing: "card A/1",
      chapterOf: (key) => (key === track.key ? parent : undefined),
    });
    await listen.toggle(track);
    expect(calls).toEqual([
      {
        path: "/api/v1/builder/library/card%20A%2F1/listen",
        body: { chapter_key: "03", track_key: "t7" },
      },
    ]);
    expect(listen.source).toBe("card");
  });

  it("keeps only the newest row when a second is started before the first answers", async () => {
    let release: (value: Blob) => void = () => {};
    const slow: Picked = {
      ...file(),
      open: () => new Promise<Blob>((resolve) => (release = resolve)),
    };
    const listen = new DraftListen({ editing: "", chapterOf: () => undefined });
    const first = row({ title: "Slow" }, slow),
      second = row({ title: "Quick" }, file("quick"));
    const waiting = listen.toggle(first);
    await listen.toggle(second);
    const playing = listen.url;
    release(new Blob(["slow"]));
    await waiting;
    expect(listen).toMatchObject({ key: second.key, state: "playing", url: playing });
  });

  it("stops when the player cannot play what it was given", async () => {
    const listen = new DraftListen({ editing: "", chapterOf: () => undefined });
    const one = row({ title: "One" }, file());
    await listen.toggle(one);
    listen.failed();
    expect(listen).toMatchObject({ key: one.key, state: "failed", url: "" });
  });
});
