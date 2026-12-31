import { describe, expect, it } from "vitest";
import {
  markRecord,
  pageMayRecord,
  recordFailure,
  recordingFile,
  recordLimit,
  recordType,
  takeRecordMark,
} from "./recording";

const browser =
  (...types: string[]) =>
  (type: string) =>
    types.includes(type);

function store(): Storage {
  const kept = new Map<string, string>();
  return {
    getItem: (key: string) => kept.get(key) ?? null,
    setItem: (key: string, value: string) => void kept.set(key, value),
    removeItem: (key: string) => void kept.delete(key),
  } as Storage;
}

describe("recording a chapter", () => {
  // An iPhone records MP4 with AAC in it. Firefox records Ogg. A browser that records WebM
  // may put Opus in an MP4 when no codec is named, and Yoto is not known to take Opus in
  // MP4 or WebM: such a browser records WebM, and only where the server makes an MP3 of it.
  it("records what goes to Yoto as it is first, and WebM only where the server converts", () => {
    const aac = "audio/mp4;codecs=mp4a.40.2",
      webm = ["audio/webm;codecs=opus", "audio/webm"];
    const iphone = browser(aac, "audio/mp4"),
      olderIphone = browser("audio/mp4"),
      firefox = browser("audio/ogg;codecs=opus", ...webm),
      chrome = browser(aac, "audio/mp4", ...webm),
      noAac = browser("audio/mp4", ...webm); // the test browser, and Chrome without an AAC encoder
    expect(recordType(iphone, false)).toMatchObject({ type: aac, ending: "m4a", converted: false });
    expect(recordType(olderIphone, false)).toMatchObject({ type: "audio/mp4", ending: "m4a" });
    expect(recordType(firefox, true)).toMatchObject({ kept: "audio/ogg", ending: "ogg" });
    expect(recordType(chrome, false)).toMatchObject({ type: aac, kept: "audio/mp4" });
    expect(recordType(noAac, true)).toMatchObject({
      type: "audio/webm;codecs=opus",
      kept: "audio/webm",
      ending: "webm",
      converted: true,
    });
    expect(recordType(noAac, false)).toBeNull();
    expect(recordType(browser(...webm), false)).toBeNull();
    expect(recordType(browser(), true)).toBeNull();
  });

  it("lets one recording run an hour, or one track's limit when that is less", () => {
    expect(recordLimit(3600)).toBe(3600);
    expect(recordLimit(7200)).toBe(3600);
    expect(recordLimit(1800.9)).toBe(1800);
  });

  it("names the file after the chapter and when it was made", () => {
    const made = new Date(2026, 11, 20, 9, 5, 59);
    expect(recordingFile('Gran: "The  Gruffalo" / part 1?', "m4a", made)).toBe(
      "Gran The Gruffalo part 1 2026-12-20 09.05.m4a",
    );
    expect(recordingFile("Recording", "webm", new Date(2027, 0, 3, 23, 40))).toBe(
      "Recording 2027-01-03 23.40.webm",
    );
    expect(recordingFile("a".repeat(200), "ogg", made)).toBe(
      `${"a".repeat(80)} 2026-12-20 09.05.ogg`,
    );
  });

  it("says why the microphone could not be used", () => {
    const named = (name: string) => Object.assign(new Error("x"), { name });
    expect(recordFailure(named("NotAllowedError"))).toBe("record_denied");
    expect(recordFailure(named("SecurityError"))).toBe("record_denied");
    expect(recordFailure(named("NotFoundError"))).toBe("record_no_microphone");
    expect(recordFailure(named("NotReadableError"))).toBe("record_in_use");
    expect(recordFailure(named("TypeError"))).toBe("record_failed");
    expect(recordFailure("nothing")).toBe("record_failed");
  });

  // Only Studio's own address is served with leave to use the microphone.
  it("knows a page loaded at Studio's own address from one loaded anywhere else", () => {
    expect(pageMayRecord("https://kb.example/studio")).toBe(true);
    expect(pageMayRecord("https://kb.example/studio?draft=7")).toBe(true);
    expect(pageMayRecord("/studio?draft=new")).toBe(true);
    for (const other of [
      "https://kb.example/",
      "https://kb.example/library",
      "https://kb.example/studio/",
      "https://kb.example/studio/record",
      "https://kb.example/pixel",
      "https://kb.example/library?next=/studio",
      "",
    ])
      expect(pageMayRecord(other)).toBe(false);
  });

  it("acts once on a mark left just before the page loaded again", () => {
    const kept = store();
    markRecord(kept, 1_000_000);
    expect(takeRecordMark(kept, 1_002_000)).toBe(true);
    expect(takeRecordMark(kept, 1_002_500)).toBe(false);
    markRecord(kept, 1_000_000);
    expect(takeRecordMark(kept, 1_031_000)).toBe(false); // left too long ago
    expect(takeRecordMark(kept, 1_031_000)).toBe(false); // and gone all the same
    kept.setItem("kb-record-after-load", "soon");
    expect(takeRecordMark(kept, 1_000_000)).toBe(false);
    expect(takeRecordMark(store(), 1_000_000)).toBe(false);
  });
});
