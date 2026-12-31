import { describe, expect, it } from "vitest";
import { referenceID, readTag } from "./nfc";

const record = (value: string) => ({
  recordType: "url",
  data: new DataView(new TextEncoder().encode(value).buffer),
});
describe("physical card references", () => {
  it("separates case-sensitive IDs from signed tag data", () => {
    for (const url of ["https://share.yoto.co/p/AbC12?p=secret", "https://yoto.io/AbC12"]) {
      expect(readTag({ message: { records: [record(url)] }, serialNumber: "private" })).toEqual({
        id: "AbC12",
      });
    }
  });
  it("rejects other sites and ambiguous paths before URL normalization", () => {
    for (const url of [
      "http://yoto.io/A",
      "https://user@yoto.io/A",
      "https://yoto.io:443/A",
      "https://yoto.io.evil.test/A",
      "https://yoto.io/a/../B",
      "https://yoto.io/%42",
      "https://yoto.io/A#private",
      "https://share.yoto.co/p/A/B",
      "https://example.test/A",
    ]) {
      expect(referenceID(url)).toBeNull();
    }
  });
  it("distinguishes empty, unreadable, and ambiguous records", () => {
    expect(readTag({ message: { records: [] } })).toEqual({ error: "empty" });
    expect(readTag({})).toEqual({ error: "unreadable" });
    const url = record("https://yoto.io/A");
    expect(readTag({ message: { records: [url, url] } })).toEqual({ error: "unsupported" });
  });
});
