import { afterEach, describe, expect, it, vi } from "vitest";
import {
  decodeCheckinStatus,
  formatCheckinTime,
  getCheckinStatus,
  saveCheckinEnabled,
} from "./checkin";

const samplePayload = `{
  "install_id": "550e8400-e29b-41d4-a716-446655440000",
  "version": "0.1.0",
  "modules": {
    "players": "0.1.0",
    "studio": "0.1.0"
  },
  "arch": "amd64",
  "origin_mode": "https"
}`;

const validStatus = {
  enabled: true,
  endpoint_configured: true,
  last_sent_at: 1766400000,
  last_status: "ok",
  last_payload_json: samplePayload,
  preview_json: samplePayload,
  worker_url: "https://github.com/clevermischief/kit-and-bard-checkin",
};

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("checkin client", () => {
  it("decodes a valid status payload", () => {
    expect(decodeCheckinStatus(validStatus)).toEqual(validStatus);
  });

  it("rejects malformed responses missing required fields or with wrong types", () => {
    expect(() => decodeCheckinStatus({ ...validStatus, enabled: "yes" })).toThrow(
      "invalid_response",
    );
    expect(() => decodeCheckinStatus({ ...validStatus, last_sent_at: 1.5 })).toThrow(
      "invalid_response",
    );
    expect(() => decodeCheckinStatus({ ...validStatus, preview_json: 42 })).toThrow(
      "invalid_response",
    );
  });

  it("fetches and updates check-in state via /api/v1/system/checkin", async () => {
    const fetchMock = vi.fn().mockImplementation((_url: string, init?: RequestInit) => {
      const body = init?.method === "PUT" ? { ...validStatus, enabled: false } : validStatus;
      return Promise.resolve(
        new Response(JSON.stringify(body), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        }),
      );
    });
    vi.stubGlobal("fetch", fetchMock);

    const loaded = await getCheckinStatus();
    expect(loaded.enabled).toBe(true);
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/v1/system/checkin",
      expect.objectContaining({ method: "GET" }),
    );

    const updated = await saveCheckinEnabled(false);
    expect(updated.enabled).toBe(false);
    expect(fetchMock).toHaveBeenLastCalledWith(
      "/api/v1/system/checkin",
      expect.objectContaining({
        method: "PUT",
        body: JSON.stringify({ enabled: false }),
      }),
    );
  });

  it("formats timestamps cleanly and returns empty string for unset timestamps", () => {
    expect(formatCheckinTime(0)).toBe("");
    expect(formatCheckinTime(-5)).toBe("");
    expect(formatCheckinTime(1766400000).length).toBeGreaterThan(4);
  });
});
