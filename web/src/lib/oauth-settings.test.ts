import { afterEach, describe, expect, it, vi } from "vitest";
import { decodeOAuthSettings, getOAuthSettings, saveOAuthSettings } from "./oauth-settings";

afterEach(() => vi.unstubAllGlobals());

const sample = {
  players_mode: "inherit",
  players_client_id: "",
  effective_players_client_id: "tpc_sLNKGp8Ds6i3zQwVkbrQDw",
  effective_players_callback: "https://auth.kitandbard.com/callback",
  players_source: "default",
  env_players_configured: false,
  studio_mode: "inherit",
  studio_client_id: "",
  effective_studio_client_id: "tpc_v88cSHrrLQ2H5KVFmMvWSn",
  effective_studio_callback: "https://auth.kitandbard.com/callback",
  studio_source: "default",
  env_studio_configured: false,
  custom_redirect_uri: "",
  env_redirect_uri: "",
  default_redirect_uri: "https://home.example/yoto/callback",
  relay_url: "https://auth.kitandbard.com/callback",
  default_players_client_id: "tpc_sLNKGp8Ds6i3zQwVkbrQDw",
  default_studio_client_id: "tpc_v88cSHrrLQ2H5KVFmMvWSn",
};

describe("Yoto OAuth settings client", () => {
  it("fetches and saves OAuth settings via /api/v1/system/oauth", async () => {
    const fetchMock = vi.fn().mockImplementation((_url: string, init?: RequestInit) => {
      const body =
        init?.method === "PUT"
          ? {
              ...sample,
              players_mode: "custom",
              players_client_id: "own-id",
              reauth_required: ["players"],
            }
          : sample;
      return Promise.resolve(new Response(JSON.stringify(body), { status: 200 }));
    });
    vi.stubGlobal("fetch", fetchMock);

    const initial = await getOAuthSettings();
    expect(initial.effective_players_client_id).toBe("tpc_sLNKGp8Ds6i3zQwVkbrQDw");
    expect(initial.relay_url).toBe("https://auth.kitandbard.com/callback");

    const updated = await saveOAuthSettings({
      players_mode: "custom",
      players_client_id: "own-id",
      studio_mode: "inherit",
      studio_client_id: "",
      custom_redirect_uri: "",
    });
    expect(updated.players_mode).toBe("custom");
    expect(updated.reauth_required).toEqual(["players"]);
  });

  it("rejects malformed payloads", () => {
    expect(() => decodeOAuthSettings({ players_mode: 123 })).toThrow("invalid_response");
  });
});
