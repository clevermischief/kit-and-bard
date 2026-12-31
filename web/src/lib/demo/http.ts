// Shared synthetic HTTP & EventSource helpers for browser-only Demo and Hosted Studio builds.

export function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json; charset=utf-8" },
  });
}

export function noContent(): Response {
  return new Response(null, { status: 204 });
}

export function errorResponse(
  code: string,
  status = 400,
  extra?: Record<string, unknown>,
): Response {
  return jsonResponse({ error: code, ...extra }, status);
}

export async function readJSONBody(init?: RequestInit): Promise<Record<string, unknown>> {
  if (!init?.body) return {};
  if (typeof init.body === "string") {
    const parsed: unknown = JSON.parse(init.body);
    return typeof parsed === "object" && parsed !== null && !Array.isArray(parsed)
      ? (parsed as Record<string, unknown>)
      : {};
  }
  return {};
}

export function requestURL(input: RequestInfo | URL): URL {
  if (input instanceof URL) return input;
  const raw = typeof input === "string" ? input : input.url;
  const base = typeof location !== "undefined" ? location.origin : "https://demo.kitandbard.com";
  return new URL(raw, base);
}

export function requestMethod(input: RequestInfo | URL, init?: RequestInit): string {
  if (init?.method) return init.method.toUpperCase();
  if (typeof input !== "string" && !(input instanceof URL) && input.method) {
    return input.method.toUpperCase();
  }
  return "GET";
}

type SSEHandler = (event: MessageEvent) => void;

/** In-memory EventSource replacement for synthetic local SSE feeds (zero network). */
export class SyntheticEventSource {
  static readonly CONNECTING = 0;
  static readonly OPEN = 1;
  static readonly CLOSED = 2;

  readonly CONNECTING = 0;
  readonly OPEN = 1;
  readonly CLOSED = 2;
  readonly withCredentials = false;
  readonly url: string;
  readyState = 0;
  onopen: ((ev: Event) => void) | null = null;
  onerror: ((ev: Event) => void) | null = null;
  onmessage: SSEHandler | null = null;

  #listeners = new Map<string, Set<SSEHandler>>();
  #unsubscribe: (() => void) | null = null;

  constructor(url: string, subscribe: (es: SyntheticEventSource) => () => void) {
    this.url = url;
    this.#unsubscribe = subscribe(this);
    queueMicrotask(() => {
      if (this.readyState === this.CLOSED) return;
      this.readyState = this.OPEN;
      this.onopen?.(new Event("open"));
    });
  }

  addEventListener(type: string, listener: EventListenerOrEventListenerObject): void {
    const fn: SSEHandler =
      typeof listener === "function" ? (ev) => listener(ev) : (ev) => listener.handleEvent(ev);
    let set = this.#listeners.get(type);
    if (!set) {
      set = new Set();
      this.#listeners.set(type, set);
    }
    set.add(fn);
  }

  removeEventListener(type: string, listener: EventListenerOrEventListenerObject): void {
    const set = this.#listeners.get(type);
    if (!set) return;
    if (typeof listener === "function") set.delete(listener as SSEHandler);
  }

  dispatchEvent(): boolean {
    return true;
  }

  emit(type: string, payload: unknown): void {
    if (this.readyState === this.CLOSED) return;
    const ev = new MessageEvent(type, { data: JSON.stringify(payload) });
    if (type === "message") this.onmessage?.(ev);
    for (const fn of this.#listeners.get(type) ?? []) fn(ev);
  }

  close(): void {
    if (this.readyState === this.CLOSED) return;
    this.readyState = this.CLOSED;
    this.#unsubscribe?.();
    this.#unsubscribe = null;
    this.#listeners.clear();
  }
}
