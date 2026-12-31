// Transport wiring for studio.kitandbard.com: intercepts /api/v1/* and local upload PUTs.
import { errorResponse, requestMethod, requestURL, SyntheticEventSource } from "../demo/http";
import {
  handleCoverRoutes,
  handleMediaRoutes,
  handleStudioSystemRoutes,
  handleUploadRoutes,
} from "./routes";
import { HostedStudioState, LOCAL_UPLOAD_ORIGIN } from "./state";
import type { StudioLocalStore } from "./storage";

export class HostedStudioRuntime {
  readonly state: HostedStudioState;

  constructor(store?: StudioLocalStore) {
    this.state = new HostedStudioState(store);
  }

  async handle(input: RequestInfo | URL, init?: RequestInit): Promise<Response | null> {
    const url = requestURL(input);
    const method = requestMethod(input, init);
    if (!url.pathname.startsWith("/api/v1/")) return null;
    try {
      return await this.state.exclusive(async () => this.dispatch(url, method, init));
    } catch (err) {
      const code = err instanceof Error ? err.message : "";
      if (code === "media_off") return errorResponse(code, 409);
      if (code === "media_full") return errorResponse(code, 507);
      if (code === "media_invalid") return errorResponse(code, 400);
      if (typeof window !== "undefined") window.dispatchEvent(new Event("studio-storage-failure"));
      return errorResponse("local_storage_failed", 507);
    }
  }
  private async dispatch(url: URL, method: string, init?: RequestInit) {
    if (method === "DELETE") {
      const match = /^\/api\/v1\/builder\/(drafts|drawings)\/(\d+)$/.exec(url.pathname);
      if (match) {
        const idx = await this.state.load();
        const draft = match[1] === "drafts";
        const row = (draft ? idx.drafts : idx.drawings).find((d) => d.id === Number(match[2]));
        if (row && row.revision !== Number(url.searchParams.get("revision")))
          return errorResponse(draft ? "draft_changed" : "drawing_changed", 409);
      }
    }
    return (
      (await this.state.handleDrafts(url.pathname, method, init)) ??
      (await this.state.handleDrawings(url.pathname, method, init)) ??
      (await handleCoverRoutes(this.state, url.pathname, method, init)) ??
      (await handleMediaRoutes(this.state, url, method, init)) ??
      (await handleUploadRoutes(this.state, url.pathname, method, init)) ??
      (await handleStudioSystemRoutes(this.state, url.pathname, method)) ??
      errorResponse("hosted_studio_unavailable", 404)
    );
  }
}

function patchLocalUploads(runtime: HostedStudioRuntime): void {
  if (typeof XMLHttpRequest === "undefined") return;
  const origOpen = XMLHttpRequest.prototype.open;
  const origSend = XMLHttpRequest.prototype.send;
  const origSetHeader = XMLHttpRequest.prototype.setRequestHeader;
  const localTargets = new WeakMap<XMLHttpRequest, { id: string; contentType: string }>();

  XMLHttpRequest.prototype.open = function (
    method: string,
    url: string | URL,
    async?: boolean,
    username?: string | null,
    password?: string | null,
  ): void {
    const raw = String(url);
    if (method.toUpperCase() === "PUT" && raw.startsWith(`${LOCAL_UPLOAD_ORIGIN}/upload/`)) {
      localTargets.set(this, {
        id: raw.slice(`${LOCAL_UPLOAD_ORIGIN}/upload/`.length),
        contentType: "audio/mpeg",
      });
      return;
    }
    origOpen.call(this, method, url, async ?? true, username ?? null, password ?? null);
  };

  XMLHttpRequest.prototype.setRequestHeader = function (name: string, value: string): void {
    const target = localTargets.get(this);
    if (target) {
      if (name.toLowerCase() === "content-type") target.contentType = value;
      return;
    }
    origSetHeader.call(this, name, value);
  };

  XMLHttpRequest.prototype.send = function (body?: Document | XMLHttpRequestBodyInit | null): void {
    const target = localTargets.get(this);
    if (!target) {
      origSend.call(this, body);
      return;
    }
    const blob = body instanceof Blob ? body : new Blob([]);
    void blob.arrayBuffer().then(async (buf) => {
      await runtime.state.storeUploadedBytes(target.id, new Uint8Array(buf), target.contentType);
      Object.defineProperty(this, "status", { configurable: true, value: 200 });
      const progressEv = new ProgressEvent("progress", {
        lengthComputable: true,
        loaded: buf.byteLength,
        total: buf.byteLength,
      });
      if (this.upload.onprogress) this.upload.onprogress.call(this, progressEv);
      const loadEv = new ProgressEvent("load");
      if (this.onload) this.onload.call(this, loadEv);
    });
  };
}

export function installHostedStudioTransport(
  runtime = new HostedStudioRuntime(),
): HostedStudioRuntime {
  const nativeFetch = globalThis.fetch.bind(globalThis);
  globalThis.fetch = async (input: RequestInfo | URL, init?: RequestInit): Promise<Response> => {
    const handled = await runtime.handle(input, init);
    if (handled) return handled;
    return nativeFetch(input, init);
  };
  patchLocalUploads(runtime);
  const StudioES = function (this: unknown, url: string | URL) {
    return new SyntheticEventSource(String(url), () => () => {});
  } as unknown as typeof EventSource;
  Object.assign(StudioES, { CONNECTING: 0, OPEN: 1, CLOSED: 2 });
  globalThis.EventSource = StudioES;
  return runtime;
}
