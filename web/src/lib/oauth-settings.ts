import { request } from "./api";
import type { OAuthSettingsUpdate, OAuthSettingsView } from "./api/types.gen";

function text(value: Record<string, unknown>, key: string): string {
  const field = value[key];
  if (typeof field !== "string") throw new Error("invalid_response");
  return field;
}

function flag(value: Record<string, unknown>, key: string): boolean {
  const field = value[key];
  if (typeof field !== "boolean") throw new Error("invalid_response");
  return field;
}

function stringList(value: Record<string, unknown>, key: string): string[] | undefined {
  const field = value[key];
  if (field === undefined || field === null) return undefined;
  if (!Array.isArray(field) || field.some((entry) => typeof entry !== "string")) {
    throw new Error("invalid_response");
  }
  return field as string[];
}

export function decodeOAuthSettings(value: Record<string, unknown>): OAuthSettingsView {
  const reauth = stringList(value, "reauth_required");
  return {
    players_mode: text(value, "players_mode"),
    players_client_id: text(value, "players_client_id"),
    effective_players_client_id: text(value, "effective_players_client_id"),
    effective_players_callback: text(value, "effective_players_callback"),
    players_source: text(value, "players_source"),
    env_players_configured: flag(value, "env_players_configured"),
    studio_mode: text(value, "studio_mode"),
    studio_client_id: text(value, "studio_client_id"),
    effective_studio_client_id: text(value, "effective_studio_client_id"),
    effective_studio_callback: text(value, "effective_studio_callback"),
    studio_source: text(value, "studio_source"),
    env_studio_configured: flag(value, "env_studio_configured"),
    custom_redirect_uri: text(value, "custom_redirect_uri"),
    env_redirect_uri: text(value, "env_redirect_uri"),
    default_redirect_uri: text(value, "default_redirect_uri"),
    relay_url: text(value, "relay_url"),
    default_players_client_id: text(value, "default_players_client_id"),
    default_studio_client_id: text(value, "default_studio_client_id"),
    ...(reauth !== undefined ? { reauth_required: reauth } : {}),
  };
}

export async function getOAuthSettings(signal?: AbortSignal): Promise<OAuthSettingsView> {
  const value = await request("/api/v1/system/oauth", undefined, "GET", signal);
  return decodeOAuthSettings(value);
}

export async function saveOAuthSettings(
  update: OAuthSettingsUpdate,
  signal?: AbortSignal,
): Promise<OAuthSettingsView> {
  const value = await request("/api/v1/system/oauth", update, "PUT", signal);
  return decodeOAuthSettings(value);
}
