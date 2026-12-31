import { describe, expect, it } from "vitest";
import type { Item } from "./api/types.gen";
import { rowSummary } from "./builder-row-status";
import type { Row } from "./builder-session.svelte";

let key = 1;
const row = (item: Partial<Item>, more: Partial<Row> = {}): Row => ({
  key: key++,
  item: { title: "A chapter", ...item } as Item,
  progress: null,
  failure: "",
  check: null,
  checking: false,
  webCheck: null,
  tracks: [],
  ...more,
});
const audio = { sha256: "a", format: "mp3", duration: 600, file_size: 1000, loudnorm: false };

// What a closed chapter says under its title: one short line that a parent can act on.
describe("rowSummary", () => {
  it("says how the chapter's own audio stands", () => {
    expect(rowSummary(row({ audio }))).toEqual({
      text: "Ready · 10:00",
      failed: false,
    });
    expect(rowSummary(row({}, { progress: 0.42 }))).toEqual({
      text: "Uploading 42%",
      failed: false,
    });
  });

  it("names a stream and a chapter with nothing in it", () => {
    expect(rowSummary(row({ stream: { url: "https://radio.example/live" } }))).toEqual({
      text: "Plays from a web address",
      failed: false,
    });
    expect(rowSummary(row({}))).toEqual({ text: "No audio yet", failed: false });
  });

  it("marks audio that failed, so the row shows it without being opened", () => {
    const failed = rowSummary(row({}, { failure: "transcode_timeout" }));
    expect(failed.failed).toBe(true);
    expect(failed.text).not.toBe("");
    // A failure counts before the kind of chapter: a stream that failed is still a failure.
    expect(
      rowSummary(row({ stream: { url: "https://radio.example/live" } }, { failure: "x" })).failed,
    ).toBe(true);
  });

  // A chapter Studio made from a kept file: 53:20 of listening from a piece that is
  // 1:06:40 of the file, a quarter faster.
  it("says when a chapter was made to play faster, and how a kept piece stands", () => {
    const made = {
      job: "j",
      service: 0,
      item: "",
      piece: "pc-1",
      layout: "parts",
      seconds: 3200,
      media: 7,
    };
    const fast = { ...audio, duration: 3200 };
    expect(rowSummary(row({ audio: fast, copy: { ...made, tempo: 125 } })).text).toBe(
      "Ready · 53:20 · 1.25× speed",
    );
    expect(rowSummary(row({ audio: fast, copy: { ...made, tempo: 110 } })).text).toBe(
      "Ready · 53:20 · 1.1× speed",
    );
    expect(rowSummary(row({ audio: fast, copy: made })).text).toBe("Ready · 53:20");
    expect(rowSummary(row({ copy: made })).text).toBe("Waiting to be cut");
    expect(rowSummary(row({ copy: made }, { copyState: "copying" })).text).toBe(
      "Studio is making this chapter",
    );
    // A piece of a connected title keeps its own words.
    expect(rowSummary(row({ copy: { ...made, media: 0, service: 3, item: "b" } })).text).toBe(
      "Waiting to be copied",
    );
    expect(rowSummary(row({ copy: made }, { failure: "copy_kept_gone" }))).toEqual({
      text: "The file is no longer in your files. Add it again.",
      failed: true,
    });
  });

  it("counts a chapter's tracks, and one failed track speaks for the chapter", () => {
    const track = () => row({ audio });
    expect(rowSummary(row({}, { tracks: [track()] })).text).toBe("1 track");
    expect(rowSummary(row({}, { tracks: [track(), track(), track()] }))).toEqual({
      text: "3 tracks",
      failed: false,
    });
    expect(
      rowSummary(row({}, { tracks: [track(), row({}, { failure: "transcode_timeout" })] })),
    ).toEqual({ text: "A track needs a look.", failed: true });
  });
});
