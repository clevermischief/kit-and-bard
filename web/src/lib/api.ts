import { parseModules } from "./modules";
import type {
  SetupStatus,
  AccountStatus,
  SessionList,
  Principal,
  SystemStatus,
} from "./api/types.gen";

// Narrow untrusted JSON at the boundary; never display server exception text.
export function record(value: unknown): Record<string, unknown> {
  if (typeof value !== "object" || value === null || Array.isArray(value)) {
    throw new Error("invalid_response");
  }
  return value as Record<string, unknown>;
}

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

function number(value: Record<string, unknown>, key: string): number {
  const field = value[key];
  if (typeof field !== "number" || !Number.isSafeInteger(field))
    throw new Error("invalid_response");
  return field;
}

export async function getSetup(): Promise<SetupStatus> {
  const setupJSON = dashboardJSON(
    (code) => new Error(code === "api_key_required" ? code : "request_failed"),
  );
  const value = record(await setupJSON("/api/v1/setup/status", "GET"));
  const mode = text(value, "auth_mode");
  if (mode !== "admin" && mode !== "none") throw new Error("invalid_response");
  const callback = text(value, "callback_url");
  const paste = flag(value, "paste_callback");
  return {
    modules: parseModules(value["modules"]),
    auth_mode: mode,
    needs_claim: flag(value, "needs_claim"),
    yoto_configured: flag(value, "yoto_configured"),
    studio_configured: flag(value, "studio_configured"),
    callback_url: callback,
    studio_callback_url:
      typeof value["studio_callback_url"] === "string" ? value["studio_callback_url"] : callback,
    https: flag(value, "https"),
    paste_callback: paste,
    studio_paste_callback:
      typeof value["studio_paste_callback"] === "boolean" ? value["studio_paste_callback"] : paste,
    using_relay: typeof value["using_relay"] === "boolean" ? value["using_relay"] : false,
    studio_using_relay:
      typeof value["studio_using_relay"] === "boolean" ? value["studio_using_relay"] : false,
  };
}

export async function getIdentity(): Promise<Principal> {
  const value = await request("/api/v1/auth/me");
  const role = text(value, "role");
  if (role !== "admin") throw new Error("invalid_response");
  return { id: number(value, "id"), name: text(value, "name"), role };
}

export async function getAccount(): Promise<AccountStatus> {
  const value = await request("/api/v1/yoto/account");
  return { status: text(value, "status"), studio: text(value, "studio") };
}

export async function getSystemStatus(): Promise<SystemStatus> {
  const value = await request("/api/v1/system/status");
  return {
    ready: flag(value, "ready"),
    storage: text(value, "storage"),
    web: text(value, "web"),
    authentication: text(value, "authentication"),
    account: text(value, "account"),
    studio_account: text(value, "studio_account"),
    needs_admin: flag(value, "needs_admin"),
  };
}

export async function getSessions(): Promise<SessionList> {
  const value = await request("/api/v1/auth/sessions");
  if (!Array.isArray(value["sessions"])) throw new Error("invalid_response");
  return {
    sessions: value["sessions"].map((entry: unknown) => {
      const row = record(entry);
      return {
        id: text(row, "id"),
        created_at: number(row, "created_at"),
        expires_at: number(row, "expires_at"),
        current: flag(row, "current"),
      };
    }),
  };
}

export function authorizationURL(value: unknown): string {
  const raw = text(record(value), "url");
  const url = new URL(raw);
  if (
    url.origin !== "https://login.yotoplay.com" ||
    url.pathname !== "/authorize" ||
    url.username ||
    url.password
  ) {
    throw new Error("invalid_authorization_url");
  }
  return raw;
}

/** The message of a request that never reached the server, as opposed to one it refused. */
export const UNREACHABLE = "unreachable";

type ErrorFactory = (code: string, details: Record<string, unknown>) => Error;

export function dashboardJSON(errorFactory?: ErrorFactory) {
  return async (
    path: string,
    method: string,
    body?: unknown,
    signal?: AbortSignal,
  ): Promise<unknown> => {
    const options: RequestInit = { method, credentials: "same-origin", cache: "no-store" };
    if (signal) options.signal = signal;
    if (method !== "GET") {
      options.headers = { "Content-Type": "application/json" };
      options.body = JSON.stringify(body === undefined ? {} : body);
    }
    let response: Response;
    try {
      response = await fetch(path, options);
    } catch (error) {
      signal?.throwIfAborted();
      if (error instanceof TypeError) throw new Error(UNREACHABLE, { cause: error });
      throw error;
    }
    if (!response.ok) {
      if (!errorFactory) throw new Error("request_failed");
      let details: Record<string, unknown> = {};
      try {
        details = record(await response.json());
      } catch {
        signal?.throwIfAborted();
      }
      throw errorFactory(
        typeof details["error"] === "string" ? details["error"] : "request_failed",
        details,
      );
    }
    return response.status === 204 ? null : response.json();
  };
}

const json = dashboardJSON();

export async function request(
  path: string,
  body?: unknown,
  method = "POST",
  signal?: AbortSignal,
): Promise<Record<string, unknown>> {
  return record(await json(path, body === undefined ? "GET" : method, body, signal));
}
