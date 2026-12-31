import { describe, expect, it } from "vitest";
import { formatVersionLine, parseBoot } from "./boot";
import { formatSupportSummary } from "./support";
import type { SupportSummary } from "./api/types.gen";

describe("boot version identity and source URL", () => {
  it("parses module versions, source URL, and license safely", () => {
    const boot = parseBoot(
      JSON.stringify({
        edition: "community",
        version: "0.1.0",
        modules: ["players", "studio"],
        module_versions: { players: "0.1.0", studio: "0.1.0" },
        source_url: "https://github.com/clevermischief/kit-and-bard",
        license: "AGPL-3.0-only",
      }),
    );
    expect(boot.version).toBe("0.1.0");
    expect(boot.module_versions).toEqual({ players: "0.1.0", studio: "0.1.0" });
    expect(boot.source_url).toBe("https://github.com/clevermischief/kit-and-bard");
    expect(boot.license).toBe("AGPL-3.0-only");
    expect(
      formatVersionLine(boot, { app: "Kit & Bard", players: "Players", studio: "Studio" }),
    ).toBe("Kit & Bard 0.1.0 · Players 0.1.0 · Studio 0.1.0");
  });

  it("rejects unsafe source URLs and falls back to default", () => {
    const boot = parseBoot(
      JSON.stringify({
        version: "0.1.0",
        source_url: "javascript:alert(1)",
      }),
    );
    expect(boot.source_url).toBe("https://github.com/clevermischief/kit-and-bard");
  });
});

describe("formatSupportSummary", () => {
  it("formats sanitized summary text including capabilities and request id", () => {
    const sample: SupportSummary = {
      version: "0.1.0",
      edition: "community",
      license: "AGPL-3.0-only",
      source_url: "https://github.com/clevermischief/kit-and-bard",
      modules: [
        { module: "players", version: "0.1.0" },
        { module: "studio", version: "0.1.0" },
      ],
      platform: "linux/arm64",
      go_version: "go1.26.12",
      auth_mode: "none",
      https: false,
      ready: true,
      storage: "ok",
      storage_layout: "combined",
      schemas: [
        { store: "combined", version: 37 },
        { store: "studio", version: 16 },
      ],
      account: "ok",
      studio_account: "not_linked",
      health_state: "ok",
      dependencies: [
        { kind: "api", status: "reachable" },
        { kind: "broker", status: "reachable" },
      ],
      helpers: {
        seven_zip: true,
        ffmpeg: true,
        studio_media: true,
        review_encoder: false,
      },
      players: [
        {
          model: "v3",
          firmware: "2.26.4",
          connection: "online",
          mqtt_session: "connected",
          night_light: true,
          day_night: true,
          headphones: false,
        },
      ],
      request_id: "req-abc123",
    };

    const text = formatSupportSummary(sample);
    expect(text).toContain("Kit & Bard 0.1.0 (community, AGPL-3.0-only)");
    expect(text).toContain("Modules: players 0.1.0, studio 0.1.0");
    expect(text).toContain("Platform: linux/arm64 · go1.26.12");
    expect(text).toContain("Schemas: combined=v37, studio=v16");
    expect(text).toContain("Dependencies: api=reachable, broker=reachable");
    expect(text).toContain(
      "v3 (fw 2.26.4): online, mqtt=connected, night_light=yes, day_night=yes, headphones=no",
    );
    expect(text).toContain("Request ID: req-abc123");
  });
});
