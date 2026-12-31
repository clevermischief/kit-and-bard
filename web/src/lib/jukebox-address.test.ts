import { describe, expect, it } from "vitest";
import { pageArrows, pageLayout, pageSecret, pageShift, pageTheme } from "./jukebox-address";

const KEY = "Qm9vay1zaGVsZi1yYWNjb29uLWx5cmUtdGFpbC1kZW0";

describe("jukebox page address", () => {
  it("reads the key from /jukebox/<key> and nothing else", () => {
    expect(pageSecret(`/jukebox/${KEY}`)).toBe(KEY);
    expect(pageSecret(`/jukebox/kb_${KEY}`)).toBe(`kb_${KEY}`); // current key format
    expect(pageSecret(`/jukebox/xx_${KEY}`)).toBe("");
    expect(pageSecret(`/jukebox/${KEY}/`)).toBe(KEY);
    expect(pageSecret(`/jukebox/${KEY}x`)).toBe("");
    expect(pageSecret(`/jukebox/../api/v1/${KEY}`)).toBe("");
    expect(pageSecret("/")).toBe("");
  });

  it("takes only known themes", () => {
    expect(pageTheme("?theme=dim")).toBe("dim");
    expect(pageTheme("?theme=system")).toBe("system");
  });

  it("reads how far to move the players from the address", () => {
    expect(pageShift("?shift=80")).toBe(80);
    expect(pageShift("?theme=dim&shift=600")).toBe(600);
    expect(pageShift("")).toBe(0);
    for (const bad of ["?shift=601", "?shift=-5", "?shift=1.5", "?shift=80px", "?shift="])
      expect(pageShift(bad)).toBe(0);
    expect(pageTheme("?theme=neon")).toBe("");
    expect(pageTheme("")).toBe("");
  });

  it("reads the arrows and the layout", () => {
    expect(pageArrows("?arrows=on")).toBe(true);
    expect(pageArrows("?theme=dim&arrows=1")).toBe(true);
    expect(pageArrows("?arrows=off")).toBe(false);
    expect(pageArrows("")).toBe(false);
    expect(pageLayout("?layout=columns")).toBe("columns");
    expect(pageLayout("?layout=compact")).toBe("compact");
    expect(pageLayout("?layout=rows")).toBe("");
    expect(pageLayout("")).toBe("");
  });
});
