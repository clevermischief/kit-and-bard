import { afterEach, describe, expect, it, vi } from "vitest";
import { buildBackup, confirmMark, decodeReady, passwordLength, passwordMark } from "./backup";

afterEach(() => vi.unstubAllGlobals());
const ready = {
  token: "a".repeat(64),
  file_name: "20261104T130500-0500-kit-and-bard-backup.7z",
  size: 2048,
  sha256: "b".repeat(64),
  encrypted: true,
  expires_at: 1,
};

describe("backup download", () => {
  it("explains a missing Studio original before offering a download", async () => {
    const response = new Response(JSON.stringify({ error: "backup_media_unavailable" }), {
      status: 503,
    });
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(response));
    await expect(
      buildBackup({ encrypted: false, password: "", hide_names: false, file_name: "f" }),
    ).rejects.toThrow("backup_media_unavailable");
  });

  it("decodes a built file and refuses odd names or hashes", () => {
    expect(decodeReady(ready).file_name).toBe(ready.file_name);
    for (const change of [
      { token: "../x" },
      { sha256: "short" },
      { file_name: "x.exe" },
      { size: 0 },
    ])
      expect(() => decodeReady({ ...ready, ...change })).toThrow();
  });
  it("keeps the server's password rule as the error", async () => {
    vi.stubGlobal(
      "fetch",
      vi
        .fn()
        .mockResolvedValue(
          new Response(JSON.stringify({ error: "password_common" }), { status: 400 }),
        ),
    );
    await expect(
      buildBackup({ encrypted: true, password: "x", hide_names: true, file_name: "f" }),
    ).rejects.toThrow("password_common");
  });
  it("marks the password short until the minimum, then good", () => {
    expect(passwordMark("", 15, 128)).toBe("");
    expect(passwordMark("x".repeat(14), 15, 128)).toBe("short");
    expect(passwordMark("x".repeat(15), 15, 128)).toBe("good");
    expect(passwordMark("x".repeat(129), 15, 128)).toBe("wrong");
  });
  it("marks the confirmation wrong as soon as it stops matching, and good when whole", () => {
    expect(confirmMark("lantern pickle", "")).toBe("");
    expect(confirmMark("lantern pickle", "lant")).toBe("");
    expect(confirmMark("lantern pickle", "lanx")).toBe("wrong");
    expect(confirmMark("lantern pickle", "lantern pickle!")).toBe("wrong");
    expect(confirmMark("lantern pickle", "lantern pickle")).toBe("good");
  });
  it("counts code points, as NIST does", () => {
    expect(passwordLength("Grüße 👋")).toBe(7);
  });
});
