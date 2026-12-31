// Service Worker for studio.kitandbard.com: serves local covers & Studio media from OPFS/IndexedDB
// so <img> and <audio> elements load seamlessly offline across reloads.
import { StudioLocalStore } from "./lib/hosted-studio/storage";

interface ExtendableEventLike extends Event {
  waitUntil(promise: Promise<unknown>): void;
}
interface FetchEventLike extends Event {
  readonly request: Request;
  respondWith(response: Promise<Response>): void;
}
interface StudioWorkerScope {
  readonly location: Location;
  readonly clients: { claim(): Promise<void> };
  skipWaiting(): Promise<void>;
  addEventListener(
    type: "install" | "activate",
    listener: (event: ExtendableEventLike) => void,
  ): void;
  addEventListener(type: "fetch", listener: (event: FetchEventLike) => void): void;
}

const sw = globalThis as unknown as StudioWorkerScope;
const store = new StudioLocalStore();

sw.addEventListener("install", () => {
  void sw.skipWaiting();
});

sw.addEventListener("activate", (event) => {
  event.waitUntil(sw.clients.claim());
});

function mediaResponse(bytes: Uint8Array, contentType: string): Response {
  if (!/^(?:image\/(?:png|webp|jpeg|gif)|audio\/[a-z0-9.+-]+)$/i.test(contentType))
    return new Response(null, { status: 415 });
  return new Response(bytes as unknown as BodyInit, {
    headers: {
      "Content-Type": contentType,
      "Cache-Control": "no-store",
      "X-Content-Type-Options": "nosniff",
      "Content-Security-Policy": "default-src 'none'; sandbox",
    },
  });
}
async function resolveBlob(pathname: string): Promise<Response | null> {
  const coverImg = /^\/api\/v1\/builder\/covers\/(\d+)\/image$/.exec(pathname);
  if (coverImg?.[1]) {
    const blob = await store.getBlob(`cover:${coverImg[1]}`);
    if (blob) {
      return mediaResponse(blob.bytes, blob.contentType);
    }
  }
  const coverPic = /^\/api\/v1\/builder\/cover-pictures\/([0-9a-f]{64})$/.exec(pathname);
  if (coverPic?.[1]) {
    const blob = await store.getBlob(`coverpic:${coverPic[1]}`);
    if (blob) {
      return mediaResponse(blob.bytes, blob.contentType);
    }
  }
  const media = /^\/api\/v1\/studio\/media\/(\d+)\/file$/.exec(pathname);
  if (media?.[1]) {
    const blob = await store.getBlob(`media:${media[1]}`);
    if (blob) {
      return mediaResponse(blob.bytes, blob.contentType);
    }
  }
  return null;
}

sw.addEventListener("fetch", (event) => {
  const url = new URL(event.request.url);
  if (url.origin !== sw.location.origin) return;
  if (
    !url.pathname.startsWith("/api/v1/builder/cover") &&
    !url.pathname.startsWith("/api/v1/studio/media/")
  ) {
    return;
  }
  event.respondWith(
    resolveBlob(url.pathname).then((res) => res ?? new Response("Not found", { status: 404 })),
  );
});
