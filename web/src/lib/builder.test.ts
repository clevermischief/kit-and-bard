import { afterEach, describe, expect, it, vi } from "vitest";
import {
  BuilderError,
  audioType,
  byName,
  decodeDraftView,
  decodeStreamCheck,
  decodeUpload,
  duration,
  fileStem,
  moveItem,
  publishDraft,
  uploadSlot,
} from "./builder";
import { decodeDraftList } from "./builder-drafts";
import { errorLabel, failureLabel, problemLabel } from "./builder-labels";

const limits = {
  tracks: 100,
  track_seconds: 3600,
  card_seconds: 18000,
  upload_bytes: 104857600,
  card_bytes: 524288000,
  title_max: 140,
  label_max: 12,
  max_items: 500,
};
const view = {
  id: 4,
  revision: 2,
  updated_at: 1800000000000,
  draft: {
    title: "Book",
    loudnorm: false,
    items: [
      {
        title: "One",
        audio: {
          sha256: "abc",
          format: "opus",
          channels: "mono",
          duration: 61.5,
          file_size: 10,
          loudnorm: true,
        },
      },
      { title: "Two", upload: "up_2" },
      {
        title: "Radio",
        label: "R",
        web_icon: "http://lab.home/moon.png",
        stream: { url: "https://radio.example/live", format: "mp3" },
      },
    ],
  },
  plan: [{ number: 1, of: 1, title: "Book", items: 3, seconds: 1862, card_id: "" }],
  problems: [{ item: 2, code: "audio_pending" }],
};

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("builder", () => {
  it("decodes drafts, plans, problems and uploads", () => {
    const decoded = decodeDraftView(view);
    expect(decoded.draft.items[0]?.audio?.duration).toBe(61.5);
    expect(decoded.draft.items[1]?.upload).toBe("up_2");
    expect(decoded.draft.items[2]?.stream?.format).toBe("mp3");
    expect(decoded.draft.items[2]?.label).toBe("R");
    expect(decoded.draft.items[2]?.web_icon).toBe("http://lab.home/moon.png");
    expect(decoded.problems[0]?.code).toBe("audio_pending");
    expect(
      decodeDraftList({
        drafts: [{ id: 4, revision: 2, updated_at: 1, title: "Book", items: 3, cards: 0 }],
        limits,
      }).limits.upload_bytes,
    ).toBe(104857600);
    expect(
      decodeUpload({
        id: "up_2",
        title: "Two",
        state: "ready",
        audio: view.draft.items[0]?.audio,
        error: "",
      }).audio?.format,
    ).toBe("opus");
  });

  // What a chapter's audio was made from, as the server writes it: with the kept
  // file while it is there, without it once the parent has deleted the file. A piece of a
  // connected title names its title and carries none of it.
  it("reads what a chapter was made from, with its file or without", () => {
    const audio = view.draft.items[0]?.audio;
    const made = {
      job: "",
      service: 0,
      item: "",
      piece: "made",
      layout: "parts",
      seconds: 3200,
      name: "Our Book.m4a",
      from: 3200,
      to: 6400,
      tempo: 125,
    };
    const from = (copy: unknown) =>
      decodeDraftView({
        ...view,
        draft: { ...view.draft, items: [{ title: "One", audio, copy }] },
      }).draft.items[0]?.copy;
    expect(from({ ...made, media: 7 })).toEqual({ ...made, media: 7 });
    expect(from(made)).toEqual(made);
    expect(from({ ...made, media: 0 })).toEqual({ ...made, media: 0 });
    const piece = { ...made, service: 3, item: "item-17", media: 7 };
    expect(from(piece)).toEqual({
      job: "",
      service: 3,
      item: "item-17",
      piece: "made",
      layout: "parts",
      seconds: 3200,
    });
    expect(() => from({ ...made, tempo: 150 })).toThrow();
    expect(() => from({ ...made, media: -1 })).toThrow();
  });

  it("rejects unknown upload states and malformed drafts", () => {
    expect(() =>
      decodeUpload({ id: "x", title: "", state: "done", audio: null, error: "" }),
    ).toThrow();
    expect(() => decodeDraftView({ ...view, plan: "x" })).toThrow();
    expect(() =>
      decodeDraftView({
        ...view,
        draft: {
          ...view.draft,
          items: [
            {
              title: "x",
              audio: { sha256: "a", format: "opus", duration: -1, file_size: 0, loudnorm: false },
            },
          ],
        },
      }),
    ).toThrow();
  });

  it("types, sorts and names picked files", () => {
    expect(audioType({ name: "a.mp3", type: "audio/mpeg" })).toBe("audio/mpeg");
    expect(audioType({ name: "Book.M4B", type: "" })).toBe("audio/mp4");
    expect(audioType({ name: "notes.txt", type: "text/plain" })).toBe("");
    const names = ["10 End.mp3", "2 Middle.mp3", "1 Start.mp3"]
      .map((name) => ({ name }))
      .sort(byName)
      .map((f) => f.name);
    expect(names).toEqual(["1 Start.mp3", "2 Middle.mp3", "10 End.mp3"]);
    expect(fileStem("03 - The_Gruffalo.m4a")).toBe("03 - The_Gruffalo");
  });

  it("formats lengths and moves chapters", () => {
    expect(duration(61.5)).toBe("1:02");
    expect(duration(3725)).toBe("1:02:05");
    const items = [{ title: "a" }, { title: "b" }];
    expect(moveItem(items, 0, 1).map((i) => i.title)).toEqual(["b", "a"]);
    expect(moveItem(items, 1, 1)).toBe(items);
  });

  it("keeps the server's error code and problems", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(
        async () =>
          new Response(
            JSON.stringify({
              error: "invalid_draft",
              problems: [{ item: 0, code: "title_missing" }],
            }),
            { status: 422 },
          ),
      ),
    );
    const error = await publishDraft(4, 2).catch((e: unknown) => e);
    expect(error).toBeInstanceOf(BuilderError);
    expect((error as BuilderError).problems[0]?.code).toBe("title_missing");
  });

  it("decodes stream checks", async () => {
    const check = {
      status: "up",
      reason: "",
      format: "mp3",
      http_status: 200,
      playlist: true,
      home_network: false,
      listen_url: "https://cdn.example/live",
      inline: true,
      checked_at: 5,
    };
    expect(decodeStreamCheck(check).listen_url).toBe("https://cdn.example/live");
    expect(() => decodeStreamCheck({ ...check, listen_url: "javascript:alert(1)" })).toThrow();
    expect(() => decodeStreamCheck({ ...check, status: "maybe" })).toThrow();
  });

  it("only accepts an HTTPS upload address", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(
        async () =>
          new Response(
            JSON.stringify({ upload_id: "up_1", upload_url: "http://uploads.example/x" }),
          ),
      ),
    );
    await expect(uploadSlot()).rejects.toThrow();
  });

  it("labels every code", () => {
    expect(problemLabel({ item: 3, code: "track_too_long" }, limits)).toContain("60 minutes");
    expect(problemLabel({ item: 2, code: "something_new" }, limits)).toContain("Chapter 2");
    expect(problemLabel({ item: 1, code: "label_too_long" }, limits)).toContain("12 characters");
    expect(failureLabel("transcode_timeout")).toContain("too long");
    expect(errorLabel("studio_sign_in_required")).toContain("sign in");
  });
});
