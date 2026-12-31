// The service worker, served as /sw.js. It shows household alerts sent by Web Push
// and opens the app when one is tapped. It also keeps the app shell, the built page and its
// hashed files, so the app still opens and can say "Can't reach Kit & Bard" when the server
// cannot be reached. It never keeps an API answer, a player, a card or anything else
// of the household's. It imports and exports nothing, so the build emits it as one plain
// script. The few service worker types it uses are declared here, because the app's DOM
// types do not include them.

interface PushData {
  text(): string;
}
interface PushEventLike extends Event {
  readonly data: PushData | null;
  waitUntil(promise: Promise<unknown>): void;
}
interface NotificationEventLike extends Event {
  readonly notification: Notification;
  waitUntil(promise: Promise<unknown>): void;
}
interface FetchEventLike extends Event {
  readonly request: Request;
  respondWith(response: Promise<Response>): void;
  waitUntil(promise: Promise<unknown>): void;
}
interface WindowClientLike {
  readonly url: string;
  focus(): Promise<unknown>;
}
interface WorkerScope {
  addEventListener(
    type: "install" | "activate",
    listener: (event: Event & { waitUntil(promise: Promise<unknown>): void }) => void,
  ): void;
  addEventListener(type: "push", listener: (event: PushEventLike) => void): void;
  addEventListener(
    type: "notificationclick",
    listener: (event: NotificationEventLike) => void,
  ): void;
  addEventListener(type: "fetch", listener: (event: FetchEventLike) => void): void;
  skipWaiting(): Promise<void>;
  readonly clients: {
    claim(): Promise<void>;
    matchAll(options: {
      type: "window";
      includeUncontrolled: boolean;
    }): Promise<WindowClientLike[]>;
    openWindow(url: string): Promise<unknown>;
  };
  readonly registration: {
    showNotification(title: string, options: NotificationOptions): Promise<void>;
  };
  readonly location: { readonly origin: string };
}

const scope = globalThis as unknown as WorkerScope;

interface Alert {
  title: string;
  body: string;
  tag: string;
}

function parse(data: PushData | null): Alert {
  const fallback: Alert = { title: "Kit & Bard", body: "", tag: "kitandbard" };
  if (!data) return fallback;
  try {
    const value: unknown = JSON.parse(data.text());
    if (typeof value !== "object" || value === null) return fallback;
    const row = value as Record<string, unknown>;
    const pick = (key: string, otherwise: string) =>
      typeof row[key] === "string" && row[key] !== "" ? row[key] : otherwise;
    return {
      title: pick("title", fallback.title),
      body: pick("body", ""),
      tag: pick("tag", fallback.tag),
    };
  } catch {
    return fallback;
  }
}

scope.addEventListener("install", (event) => {
  event.waitUntil(scope.skipWaiting());
});
scope.addEventListener("activate", (event) => {
  event.waitUntil(scope.clients.claim());
});

const SHELL = "kb-shell-v1";

// The page's own hashed files, as the built index.html names them.
function shellFiles(html: string): string[] {
  return [
    ...new Set(
      Array.from(html.matchAll(/(?:src|href)="(\/assets\/[^"?#]+)"/g), (match) => match[1] ?? ""),
    ),
  ].filter(Boolean);
}

// Keeps the newest page. When a new build names different files, the old ones go.
async function keepShell(response: Response): Promise<void> {
  const cache = await caches.open(SHELL);
  const previous = await cache.match("/");
  const html = await response.clone().text();
  const files = shellFiles(html);
  const before = previous ? shellFiles(await previous.text()) : [];
  await cache.put("/", response);
  if (before.join() !== files.join()) {
    for (const key of await cache.keys()) {
      if (new URL(key.url).pathname.startsWith("/assets/")) await cache.delete(key);
    }
  }
  await Promise.all(
    files.map(async (file) => {
      if (await cache.match(file)) return;
      const fetched = await fetch(file);
      if (fetched.ok) await cache.put(file, fetched);
    }),
  );
}

// The network first, so a new build always wins; the kept page only when there is no answer.
async function page(event: FetchEventLike): Promise<Response> {
  try {
    const response = await fetch(event.request);
    const type = response.headers.get("Content-Type") ?? "";
    if (response.ok && type.startsWith("text/html"))
      event.waitUntil(keepShell(response.clone()).catch(() => undefined));
    return response;
  } catch (error) {
    const kept = await (await caches.open(SHELL)).match("/");
    if (kept) return kept;
    throw error;
  }
}

// The app's own pages: each is the same page, so one kept copy opens any of them offline.
const APP_PAGES = [
  "players",
  "library",
  "routines",
  "activity",
  "settings",
  "studio",
  "scan-cards",
];
function appPage(pathname: string): boolean {
  return (
    pathname === "/" ||
    pathname === "/index.html" ||
    APP_PAGES.includes(pathname.split("/")[1] ?? "")
  );
}

// Hashed files never change, so a kept copy is always right.
async function asset(request: Request): Promise<Response> {
  const cache = await caches.open(SHELL);
  const kept = await cache.match(request);
  if (kept) return kept;
  const response = await fetch(request);
  if (response.ok) await cache.put(request, response.clone());
  return response;
}

scope.addEventListener("fetch", (event) => {
  const request = event.request;
  if (request.method !== "GET") return;
  const url = new URL(request.url);
  if (url.origin !== scope.location.origin) return;
  if (request.mode === "navigate" && appPage(url.pathname)) event.respondWith(page(event));
  else if (url.pathname.startsWith("/assets/")) event.respondWith(asset(request));
});

// Every push shows a notification: browsers require it, and the household expects it.
scope.addEventListener("push", (event) => {
  const alert = parse(event.data);
  event.waitUntil(
    scope.registration.showNotification(alert.title, {
      body: alert.body,
      tag: alert.tag,
      icon: "/icon-192.png",
      badge: "/icon-192.png",
    }),
  );
});

scope.addEventListener("notificationclick", (event) => {
  event.notification.close();
  event.waitUntil(
    (async () => {
      const windows = await scope.clients.matchAll({ type: "window", includeUncontrolled: true });
      const open = windows.find((client) => client.url.startsWith(scope.location.origin));
      if (open) {
        await open.focus();
        return;
      }
      await scope.clients.openWindow("/");
    })(),
  );
});
