import { describe, expect, it } from "vitest";
import {
  applyTextSize,
  loadTextSize,
  parseTextSize,
  saveTextSize,
  TEXT_SIZE_KEY,
} from "./text-size";

function memory(start: Record<string, string> = {}) {
  const values = new Map(Object.entries(start));
  return {
    values,
    getItem: (key: string) => values.get(key) ?? null,
    setItem: (key: string, value: string) => {
      values.set(key, value);
    },
    removeItem: (key: string) => {
      values.delete(key);
    },
  };
}

describe("text size", () => {
  it("falls back to standard for anything it does not know", () => {
    expect(parseTextSize("large")).toBe("large");
    expect(parseTextSize("larger")).toBe("larger");
    expect(parseTextSize("huge")).toBe("standard");
    expect(parseTextSize(null)).toBe("standard");
  });

  it("marks the root element, and clears the mark for standard", () => {
    const root = { dataset: {} as DOMStringMap };
    applyTextSize(root, "larger");
    expect(root.dataset["text"]).toBe("larger");
    applyTextSize(root, "standard");
    expect("text" in root.dataset).toBe(false);
  });

  it("remembers a choice and forgets standard", () => {
    const storage = memory();
    saveTextSize(storage, "large");
    expect(storage.values.get(TEXT_SIZE_KEY)).toBe("large");
    expect(loadTextSize(storage)).toBe("large");
    saveTextSize(storage, "standard");
    expect(storage.values.has(TEXT_SIZE_KEY)).toBe(false);
  });

  it("works without storage", () => {
    const blocked = {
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
    expect(loadTextSize(blocked)).toBe("standard");
    expect(loadTextSize(undefined)).toBe("standard");
    expect(() => saveTextSize(blocked, "large")).not.toThrow();
  });
});
