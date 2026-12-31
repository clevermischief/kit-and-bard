// Phone push notifications: this browser subscribes with the instance's VAPID key and
// becomes an alert channel. The endpoint is a capability, so the server only ever returns a
// hash of it (endpoint_id), which this browser computes to recognise its own channel.
import type { Channel, Input } from "./api/types.gen";
import { createChannel, deleteChannel } from "./notifications";

// Why this browser cannot turn push on, or "" when it can.
export type PushBlock = "" | "no_https" | "install_first" | "unsupported" | "blocked";

export interface PushEnvironment {
  secure: boolean;
  serviceWorker: boolean;
  pushManager: boolean;
  notification: boolean;
  permission: NotificationPermission | "";
  appleMobile: boolean;
  standalone: boolean;
}

export function environment(): PushEnvironment {
  const nav = typeof navigator === "undefined" ? null : navigator;
  const agent = nav?.userAgent ?? "";
  // iPadOS reports itself as a Mac; touch points tell them apart.
  const appleMobile =
    /iPhone|iPad|iPod/.test(agent) || (/Macintosh/.test(agent) && (nav?.maxTouchPoints ?? 0) > 1);
  const standalone =
    typeof matchMedia === "function" &&
    matchMedia("(display-mode: standalone), (display-mode: fullscreen)").matches;
  return {
    secure: typeof isSecureContext === "boolean" && isSecureContext,
    serviceWorker: nav !== null && "serviceWorker" in nav,
    pushManager: typeof PushManager !== "undefined",
    notification: typeof Notification !== "undefined",
    permission: typeof Notification === "undefined" ? "" : Notification.permission,
    appleMobile,
    standalone,
  };
}

// block decides what Settings says before offering the switch. An iPhone or iPad gets push
// only from the Home Screen app (iOS 16.4 or later), so a Safari tab is told to install first.
export function block(env: PushEnvironment, serverKey: string): PushBlock {
  if (!serverKey || !env.secure) return "no_https";
  if (env.appleMobile && !env.standalone) return "install_first";
  if (!env.serviceWorker || !env.pushManager || !env.notification) return "unsupported";
  if (env.permission === "denied") return "blocked";
  return "";
}

export function decodeKey(base64url: string): Uint8Array<ArrayBuffer> {
  const padded = base64url
    .replace(/-/g, "+")
    .replace(/_/g, "/")
    .padEnd(Math.ceil(base64url.length / 4) * 4, "=");
  const raw = atob(padded);
  const out = new Uint8Array(new ArrayBuffer(raw.length));
  for (let i = 0; i < raw.length; i++) out[i] = raw.charCodeAt(i);
  return out;
}

function sameKey(a: ArrayBuffer | null, b: Uint8Array): boolean {
  if (!a || a.byteLength !== b.byteLength) return false;
  const view = new Uint8Array(a);
  return view.every((value, index) => value === b[index]);
}

// endpointID matches the server's: the first 16 bytes of SHA-256 of the endpoint, as hex.
export async function endpointID(endpoint: string): Promise<string> {
  const digest = await crypto.subtle.digest("SHA-256", new TextEncoder().encode(endpoint));
  return Array.from(new Uint8Array(digest).slice(0, 16), (b) =>
    b.toString(16).padStart(2, "0"),
  ).join("");
}

async function registration(): Promise<ServiceWorkerRegistration> {
  await navigator.serviceWorker.register("/sw.js", { scope: "/" });
  return navigator.serviceWorker.ready;
}

// current is this browser's subscription, or null.
export async function current(): Promise<PushSubscription | null> {
  const existing = await navigator.serviceWorker.getRegistration("/");
  return existing ? existing.pushManager.getSubscription() : null;
}

// ownChannel finds this browser's channel among the saved ones.
export async function ownChannel(channels: Channel[]): Promise<Channel | null> {
  const subscription = await current();
  if (!subscription) return null;
  const id = await endpointID(subscription.endpoint);
  return (
    channels.find((channel) => channel.kind === "webpush" && channel.endpoint_id === id) ?? null
  );
}

export class PushDenied extends Error {
  constructor() {
    super("push_denied");
  }
}

// turnOn asks for permission, subscribes with the server's key (renewing a subscription made
// with an older key, as after a restore from a plain backup) and saves the channel.
export async function turnOn(serverKey: string, name: string, events: string[]): Promise<Channel> {
  if ((await Notification.requestPermission()) !== "granted") throw new PushDenied();
  const reg = await registration();
  const key = decodeKey(serverKey);
  let subscription = await reg.pushManager.getSubscription();
  if (subscription && !sameKey(subscription.options.applicationServerKey, key)) {
    await subscription.unsubscribe();
    subscription = null;
  }
  subscription ??= await reg.pushManager.subscribe({
    userVisibleOnly: true,
    applicationServerKey: key,
  });
  const json = subscription.toJSON();
  const keys = { p256dh: json.keys?.["p256dh"] ?? "", auth: json.keys?.["auth"] ?? "" };
  const input: Input = {
    kind: "webpush",
    name,
    enabled: true,
    events,
    url: subscription.endpoint,
    token: "",
    clear_token: false,
    keys,
    revision: 0,
  };
  return createChannel(input);
}

// turnOff removes this browser's channel, then its subscription. A channel already removed
// by the server (the push service reported it gone) is not an error.
export async function turnOff(channel: Channel | null): Promise<void> {
  if (channel) {
    try {
      await deleteChannel(channel.id);
    } catch (error) {
      if (!(error instanceof Error && error.message === "notification_channel_not_found"))
        throw error;
    }
  }
  const subscription = await current();
  if (subscription) await subscription.unsubscribe();
}
