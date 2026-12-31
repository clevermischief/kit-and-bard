import { describe, expect, it } from "vitest";
import {
  decodeStreamStatus,
  isWebIconPath,
  streamElapsed,
  streamSummary,
  webIconPath,
} from "./streams";
import { safeArtwork } from "./player-presentation";

const status = {
  status: "down",
  reason: "timeout",
  format: "",
  http_status: 0,
  icy: false,
  playlist: false,
  head_failed: true,
  home_network: false,
  checked_at: 1800000000000,
  played_at: 0,
};

describe("streams", () => {
  it("builds web icon paths the server accepts and the player decoder keeps", () => {
    const path = webIconPath("CardA", "c 1&x", "t1");
    expect(path).toBe("/api/v1/cards/CardA/web-icon?chapter=c+1%26x&track=t1");
    expect(isWebIconPath(path)).toBe(true);
    expect(safeArtwork(path)).toBe(path);
    for (const bad of [
      "/api/v1/cards/Card A/web-icon?chapter=c1",
      "/api/v1/cards/CardA/web-icon?chapter=c1#x",
      "https://evil.test/api/v1/cards/CardA/web-icon?chapter=c1",
      "/api/v1/cards/CardA/web-icon",
    ]) {
      expect(isWebIconPath(bad)).toBe(false);
    }
    expect(() => safeArtwork("https://evil.test/icon.png")).toThrow();
  });

  it("decodes statuses strictly and words them", () => {
    expect(streamSummary(decodeStreamStatus(status))).toMatch(/not responding/);
    expect(
      streamSummary(decodeStreamStatus({ ...status, status: "up", reason: "", format: "mp3" })),
    ).toBe("Online · MP3");
    expect(
      streamSummary(decodeStreamStatus({ ...status, reason: "http_status", http_status: 404 })),
    ).toMatch(/404/);
    expect(() => decodeStreamStatus({ ...status, status: "maybe" })).toThrow();
    expect(() => decodeStreamStatus({ ...status, checked_at: -1 })).toThrow();
    expect(() => decodeStreamStatus({ ...status, icy: "yes" })).toThrow();
    expect(() => decodeStreamStatus({ ...status, played_at: undefined })).toThrow();
  });

  it("counts streaming time only once streaming has started", () => {
    expect(streamElapsed(0, 1800000000000)).toBeNull();
    expect(streamElapsed(1800000000000, 1800000065000)).toBe(65);
    expect(streamElapsed(1800000065000, 1800000000000)).toBeNull();
  });
});
