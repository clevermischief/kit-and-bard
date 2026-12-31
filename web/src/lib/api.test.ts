import { afterEach, describe, expect, it, vi } from "vitest";
import { authorizationURL, getSetup, record, request, UNREACHABLE } from "./api";

afterEach(() => vi.unstubAllGlobals());

describe("API security boundaries", () => {
  it("recognizes a blocked setup request without exposing arbitrary errors", async () => {
    const reply = (error: string) => new Response(JSON.stringify({ error }), { status: 403 });
    vi.stubGlobal(
      "fetch",
      vi
        .fn()
        .mockResolvedValueOnce(reply("api_key_required"))
        .mockResolvedValueOnce(reply("private")),
    );
    await expect(getSetup()).rejects.toThrow("api_key_required");
    await expect(getSetup()).rejects.toThrow("request_failed");
  });

  it("allows only the real HTTPS authorization origin without URL credentials", () => {
    expect(authorizationURL({ url: "https://login.yotoplay.com/authorize?state=test" })).toContain(
      "/authorize",
    );
    for (const url of [
      "javascript:alert(1)",
      "https://attacker.test/",
      "http://login.yotoplay.com/",
      "https://name:secret@login.yotoplay.com/",
    ]) {
      expect(() => authorizationURL({ url })).toThrow();
    }
    expect(() => record(null)).toThrow();
    expect(() => record([])).toThrow();
  });

  it("rejects malformed setup payloads rather than treating them as no-login mode", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue({ ok: true, json: () => Promise.resolve({ auth_mode: "local" }) }),
    );
    await expect(getSetup()).rejects.toThrow("invalid_response");
  });

  it("never surfaces an upstream exception body or password in an error", async () => {
    const json = vi.fn();
    const fetch = vi.fn().mockResolvedValue({ ok: false, json });
    vi.stubGlobal("fetch", fetch);
    await expect(request("/api/v1/auth/login", { password: "private" })).rejects.toThrow(
      "request_failed",
    );
    expect(json).not.toHaveBeenCalled();
    expect(fetch).toHaveBeenCalledWith(
      "/api/v1/auth/login",
      expect.objectContaining({ credentials: "same-origin", cache: "no-store" }),
    );
  });

  it("keeps a request that never arrived apart from one the server refused", async () => {
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue(new TypeError("Failed to fetch")));
    await expect(request("/api/v1/system/health")).rejects.toThrow(UNREACHABLE);
    const abort = new DOMException("aborted", "AbortError");
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue(abort));
    await expect(request("/api/v1/system/health")).rejects.toBe(abort);
  });
});
