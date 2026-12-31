import { describe, expect, it } from "vitest";
import { parseBoot } from "./boot";
import { createFormatters } from "./format";
import { applyTheme, loadTheme, parseTheme, saveTheme, STORAGE_KEY } from "./theme";

describe("theme", () => {
  it("falls back to system for unknown values", () => {
    expect(parseTheme("dim")).toBe("dim");
    expect(parseTheme("purple")).toBe("system");
    expect(parseTheme(null)).toBe("system");
  });

  it("sets and clears data-theme", () => {
    const root = { dataset: {} as DOMStringMap };
    applyTheme(root, "dark");
    expect(root.dataset["theme"]).toBe("dark");
    applyTheme(root, "system");
    expect(root.dataset["theme"]).toBeUndefined();
  });

  it("survives storage that throws", () => {
    const broken = {
      getItem: () => {
        throw new Error("blocked");
      },
      setItem: () => {
        throw new Error("blocked");
      },
      removeItem: () => {
        throw new Error("blocked");
      },
    };
    expect(loadTheme(broken)).toBe("system");
    expect(() => saveTheme(broken, "dark")).not.toThrow();
    expect(loadTheme(undefined)).toBe("system");
  });

  it("removes the key for system", () => {
    const store = new Map<string, string>([[STORAGE_KEY, "dark"]]);
    const storage = {
      setItem: (k: string, v: string) => void store.set(k, v),
      removeItem: (k: string) => void store.delete(k),
    };
    saveTheme(storage, "system");
    expect(store.has(STORAGE_KEY)).toBe(false);
  });
});

describe("formatters", () => {
  it("follows the locale for 12h and 24h clocks", () => {
    const at = new Date(Date.UTC(2026, 9, 21, 19, 30));
    // ICU builds differ on the space before PM (U+202F or U+0020).
    expect(createFormatters("en-US", "UTC").time(at).replace(/\s/g, " ")).toBe("7:30 PM");
    expect(createFormatters("en-GB", "UTC").time(at)).toBe("19:30");
  });

  it("formats durations as positions", () => {
    const f = createFormatters("en-US");
    expect(f.duration(245)).toBe("4:05");
    expect(f.duration(3723)).toBe("1:02:03");
    expect(f.duration(-3)).toBe("0:00");
  });

  it("formats percent from 0-100", () => {
    expect(createFormatters("en-US").percent(82)).toBe("82%");
  });
});

describe("boot payload", () => {
  it("reads the server payload and ignores junk", () => {
    expect(parseBoot('{"edition":"community","version":"0.1.0"}').version).toBe("0.1.0");
    expect(parseBoot("{}").version).toBe("dev");
    expect(parseBoot("not json").version).toBe("dev");
    expect(parseBoot("[1]").version).toBe("dev");
    expect(parseBoot(null).edition).toBe("community");
  });
});
