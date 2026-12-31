import { describe, it, expect } from "vitest";
import {
  decodeLibraryPrefs,
  DEFAULT_LIBRARY_PREFS,
  loadLibraryPrefs,
  saveLibraryPrefs,
} from "./library-prefs";

describe("remembered library view", () => {
  it("round-trips a view through storage", () => {
    const store = new Map<string, string>();
    const storage = {
      getItem: (key: string) => store.get(key) ?? null,
      setItem: (key: string, value: string) => void store.set(key, value),
    };
    const prefs = {
      kind: "myo",
      sort: "shuffle" as const,
      ascending: false,
      collection: "listener:3" as const,
      minStars: 4,
    };
    saveLibraryPrefs(storage, prefs);
    expect(loadLibraryPrefs(storage)).toEqual(prefs);
  });

  it("keeps a shuffle remembered under its old name, Random", () => {
    expect(
      decodeLibraryPrefs(JSON.stringify({ ...DEFAULT_LIBRARY_PREFS, sort: "random" })).sort,
    ).toBe("shuffle");
  });

  it("falls back to All, A-Z for anything missing, damaged or unknown", () => {
    for (const raw of [
      null,
      "",
      "{",
      "[]",
      "null",
      JSON.stringify({ ...DEFAULT_LIBRARY_PREFS, sort: "rating" }),
      JSON.stringify({ ...DEFAULT_LIBRARY_PREFS, kind: "x" }),
      JSON.stringify({ ...DEFAULT_LIBRARY_PREFS, collection: "listener:0" }),
      JSON.stringify({ ...DEFAULT_LIBRARY_PREFS, minStars: 9 }),
      JSON.stringify({ ...DEFAULT_LIBRARY_PREFS, ascending: "yes" }),
      "x".repeat(600),
    ]) {
      expect(decodeLibraryPrefs(raw)).toEqual(DEFAULT_LIBRARY_PREFS);
    }
  });

  it("survives storage that throws", () => {
    const broken = {
      getItem: () => {
        throw new Error("blocked");
      },
      setItem: () => {
        throw new Error("blocked");
      },
    };
    expect(loadLibraryPrefs(broken)).toEqual(DEFAULT_LIBRARY_PREFS);
    expect(() => saveLibraryPrefs(broken, DEFAULT_LIBRARY_PREFS)).not.toThrow();
    expect(loadLibraryPrefs(undefined)).toEqual(DEFAULT_LIBRARY_PREFS);
  });
});
