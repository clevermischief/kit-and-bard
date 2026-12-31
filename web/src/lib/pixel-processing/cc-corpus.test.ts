import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { expect, it } from "vitest";
import { record } from "../api";

it("keeps each CC evaluation image attributed, licensed and matched to its recorded bytes", () => {
  const root = join(import.meta.dirname, "../../../testdata/pixel-cc");
  const manifest: unknown = JSON.parse(readFileSync(join(root, "manifest.json"), "utf8"));
  if (!Array.isArray(manifest)) throw new Error("invalid manifest");
  expect(manifest).toHaveLength(12);
  for (const entry of manifest as unknown[]) {
    const item = record(entry);
    for (const key of ["id", "title", "author", "source", "license", "licenseUrl", "changes"]) {
      expect(typeof item[key]).toBe("string");
      expect(item[key]).not.toBe("");
    }
    expect(item["licenseUrl"]).toMatch(/^https:\/\/creativecommons\.org\/licenses\/by(?:-sa)?\//);
    const file = item["file"];
    if (typeof file !== "string" || !/^[a-z-]+\.png$/.test(file))
      throw new Error("invalid image file");
    const bytes = readFileSync(join(root, file));
    expect(createHash("sha256").update(bytes).digest("hex")).toBe(item["sha256"]);
    expect(bytes.subarray(1, 4).toString()).toBe("PNG");
    expect(bytes.readUInt32BE(16)).toBeLessThanOrEqual(640);
    expect(bytes.readUInt32BE(20)).toBeLessThanOrEqual(640);
  }
});
