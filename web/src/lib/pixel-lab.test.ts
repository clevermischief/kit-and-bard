import { afterEach, describe, expect, it, vi } from "vitest";
import { decodeSavedIcon, fileName, pixelsBase64, saveIcon, tidyName } from "./pixel-lab";

const saved = {
  ref: "yoto:#abc_1",
  media_id: "abc_1",
  image_url: "/api/v1/artwork/x",
  reused: true,
  width: 16,
  height: 16,
  frames: 1,
};

describe("pixel lab calls", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("decodes a saved icon and refuses a mismatched or foreign one", () => {
    expect(decodeSavedIcon(saved)).toEqual(saved);
    expect(() => decodeSavedIcon({ ...saved, ref: "yoto:#other" })).toThrow();
    expect(() => decodeSavedIcon({ ...saved, image_url: "https://evil.example/i.png" })).toThrow();
    expect(() => decodeSavedIcon({ ...saved, width: 99 })).toThrow();
  });

  it("encodes pixels, names and file names as the server expects", () => {
    expect(pixelsBase64(new Uint8ClampedArray([0, 255, 16]))).toBe("AP8Q");
    expect(tidyName("  Big   red  rocket ")).toBe("Big red rocket");
    expect(tidyName("a".repeat(61))).toBeUndefined();
    expect(fileName("Bedtime Moon!")).toBe("bedtime-moon.png");
    expect(fileName("…")).toBe("icon.png");
  });

  it("posts the pixels as rgba and leaves out an empty name", async () => {
    const fetch = vi.fn(async () => new Response(JSON.stringify(saved), { status: 200 }));
    vi.stubGlobal("fetch", fetch);
    await expect(saveIcon(new Uint8ClampedArray([1, 2, 3, 4]), "")).resolves.toEqual(saved);
    const [path, init] = fetch.mock.calls[0] as unknown as [string, RequestInit];
    expect(path).toBe("/api/v1/builder/icons");
    expect(JSON.parse(String(init.body))).toEqual({ format: "rgba", data: "AQIDBA==" });
    fetch.mockResolvedValueOnce(
      new Response(JSON.stringify({ error: "icon_upload_failed" }), { status: 502 }),
    );
    await expect(saveIcon(new Uint8ClampedArray(4), "x")).rejects.toMatchObject({
      code: "icon_upload_failed",
    });
  });
});
