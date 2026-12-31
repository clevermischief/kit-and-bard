import { describe, expect, it } from "vitest";
import { gifFrames, nudgeSquare, pictureAddress, pictureKind, pictureName } from "./pixel-picture";

const ascii = (s: string) => [...s].map((c) => c.charCodeAt(0));

// gif builds a 2×2 GIF with a global colour table of two colours and n frames.
function gif(n: number, extras = true): Uint8Array {
  const out = [...ascii("GIF89a"), 2, 0, 2, 0, 0x80, 0, 0, 0, 0, 0, 255, 255, 255];
  if (extras) out.push(0x21, 0xff, 11, ...ascii("NETSCAPE2.0"), 3, 1, 0, 0, 0);
  for (let i = 0; i < n; i++) {
    out.push(0x21, 0xf9, 4, 0, 10, 0, 0, 0); // graphic control: 0.1 s
    out.push(0x2c, 0, 0, 0, 0, 2, 0, 2, 0, i === 1 ? 0x80 : 0); // the second frame has a local table
    if (i === 1) out.push(0, 0, 0, 9, 9, 9);
    out.push(2, 2, 0x44, 0x01, 0); // LZW size, one data block, end
  }
  out.push(0x3b);
  return new Uint8Array(out);
}

describe("pictures", () => {
  it("knows a picture by its first bytes", () => {
    expect(pictureKind(new Uint8Array([0x89, ...ascii("PNG\r\n\x1a\n")]))).toBe("png");
    expect(pictureKind(new Uint8Array([0xff, 0xd8, 0xff, 0xe0]))).toBe("jpeg");
    expect(pictureKind(gif(1))).toBe("gif");
    expect(pictureKind(new Uint8Array(ascii("RIFF\0\0\0\0WEBPVP8 ")))).toBe("webp");
    expect(pictureKind(new Uint8Array(ascii("<svg xmlns")))).toBeUndefined();
    expect(pictureKind(new Uint8Array(ascii("BM\0\0")))).toBeUndefined();
  });

  it("counts a GIF's frames, past extensions and local colour tables", () => {
    expect(gifFrames(gif(1))).toBe(1);
    expect(gifFrames(gif(3))).toBe(3);
    expect(gifFrames(gif(2, false))).toBe(2);
    const cut = gif(3);
    expect(gifFrames(cut.subarray(0, cut.length - 6))).toBe(2); // the last frame is cut short
  });

  it("names a picture from its file or address", () => {
    expect(pictureName("red_fox-sleeping.png")).toBe("red fox sleeping");
    expect(pictureName("https://nas.home/pics/Moon%20Rise.webp")).toBe("Moon Rise");
    expect(pictureName("image.png")).toBe("");
    expect([...pictureName("a".repeat(80) + ".jpg")]).toHaveLength(60);
  });

  it("finds a lone web address in pasted text", () => {
    expect(pictureAddress("  https://example.com/cat.png \n")).toBe("https://example.com/cat.png");
    expect(pictureAddress("#comment\nhttp://nas.home/a.gif")).toBe("http://nas.home/a.gif");
    expect(pictureAddress("look at https://example.com/cat.png")).toBeUndefined();
    expect(pictureAddress("javascript:alert(1)")).toBeUndefined();
  });

  it("keeps the square window inside the picture", () => {
    const src = { width: 100, height: 60, data: new Uint8ClampedArray(100 * 60 * 4) };
    expect(nudgeSquare(src, { x: 0, y: 0, size: 40 }, -5, -5)).toEqual({ x: 0, y: 0, size: 40 });
    expect(nudgeSquare(src, { x: 50, y: 10, size: 40 }, 30, 30)).toEqual({
      x: 60,
      y: 20,
      size: 40,
    });
    expect(nudgeSquare(src, { x: 20, y: 10, size: 40 }, 0, 0, 10)).toEqual({
      x: 15,
      y: 5,
      size: 50,
    }); // grows about its centre
    expect(nudgeSquare(src, { x: 20, y: 10, size: 40 }, 0, 0, 100).size).toBe(60);
    expect(nudgeSquare(src, { x: 20, y: 10, size: 20 }, 0, 0, -100).size).toBe(16);
  });
});
