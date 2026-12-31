// Main browser transport engine for demo.kitandbard.com.
import { buildDemoArtworkMap } from "./art";
import { errorResponse, requestMethod, requestURL, SyntheticEventSource } from "./http";
import { handleExtraRoutes } from "./routes-extra";
import { handleLibraryRoutes } from "./routes-library";
import { handlePlayerRoutes } from "./routes-players";
import { DemoState } from "./state";

export class DemoRuntime {
  readonly state: DemoState;
  readonly artwork: Map<string, string>;
  #timer: ReturnType<typeof setInterval> | null = null;

  constructor(now = Date.now()) {
    this.state = new DemoState(now);
    this.artwork = buildDemoArtworkMap();
  }

  startTicker(): void {
    if (this.#timer) return;
    this.#timer = setInterval(() => this.state.tickPlayback(), 1000);
  }

  stopTicker(): void {
    if (!this.#timer) return;
    clearInterval(this.#timer);
    this.#timer = null;
  }

  reset(): void {
    this.state.reset();
  }

  async handle(input: RequestInfo | URL, init?: RequestInit): Promise<Response | null> {
    const url = requestURL(input);
    const method = requestMethod(input, init);
    const art = this.artwork.get(url.pathname);
    if (art && method === "GET") {
      return new Response(art, {
        status: 200,
        headers: { "Content-Type": "image/svg+xml; charset=utf-8" },
      });
    }
    if (!url.pathname.startsWith("/api/")) return null;
    return (
      (await handlePlayerRoutes(this.state, url.pathname, method, init)) ??
      (await handleLibraryRoutes(this.state, url.pathname, method, init)) ??
      (await handleExtraRoutes(this.state, url, method, init)) ??
      errorResponse("demo_not_implemented", 404)
    );
  }

  openEventSource(rawUrl: string): SyntheticEventSource {
    const url = requestURL(rawUrl);
    if (url.pathname.startsWith("/api/herald/v1/")) {
      return new SyntheticEventSource(rawUrl, (es) => this.state.subscribeHerald(es));
    }
    return new SyntheticEventSource(rawUrl, (es) => this.state.subscribePlayers(es));
  }
}

export function installDemoTransport(runtime = new DemoRuntime()): DemoRuntime {
  const nativeFetch = globalThis.fetch.bind(globalThis);
  globalThis.fetch = async (input: RequestInfo | URL, init?: RequestInit): Promise<Response> => {
    const handled = await runtime.handle(input, init);
    if (handled) return handled;
    return nativeFetch(input, init);
  };
  const DemoES = function (this: unknown, url: string | URL) {
    return runtime.openEventSource(String(url));
  } as unknown as typeof EventSource;
  Object.assign(DemoES, { CONNECTING: 0, OPEN: 1, CLOSED: 2 });
  globalThis.EventSource = DemoES;
  runtime.startTicker();
  return runtime;
}
