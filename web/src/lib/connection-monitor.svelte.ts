import { UNREACHABLE } from "./api";
import type { HealthReport } from "./api/types.gen";
import {
  chipFor,
  INITIAL_PHONE,
  linkOf,
  noticeFor,
  noticeKey,
  outsideURL,
  type Internet,
  type PhoneTrack,
} from "./connection";
import { decodeHealth, getHealth } from "./health";

/** How often an open, visible page asks for the server's verdict. */
export const POLL_EVERY = 60_000;
/** How long a lost connection may last before it counts, so a blip never flashes a banner. */
export const GRACE = 10_000;
/** How often an unreachable server is tried again. */
export const RETRY_EVERY = 15_000;
/** The outside check repeats at most this often while the server stays unreachable. */
export const PROBE_EVERY = 60_000;
/** How long "Everything's connected again" stays. */
export const RECOVERED_FOR = 6_000;
const PROBE_TIMEOUT = 5_000;
const CACHE_KEY = "kb-connection";
const DEFAULT_RESOLVERS = ["1.1.1.1", "8.8.8.8", "9.9.9.9"];
/** Answers whenever the internet works and resolver addresses are blocked (see reachOutside). */
const YOTO_API = "https://api.yotoplay.com/";

type StreamLike = EventTarget & { close(): void };
type Timer = ReturnType<typeof setTimeout>;
interface NetworkInformationLike extends EventTarget {
  readonly type?: string;
}

export interface MonitorDeps {
  onSignInRequired?: () => void;
  fetchHealth: () => Promise<HealthReport>;
  probe: (resolvers: string[]) => Promise<boolean>;
  openStream: () => StreamLike;
  storage: Pick<Storage, "getItem" | "setItem"> | null;
}

/** Where the outside check asks: each resolver's own address, then Yoto's API. */
export function outsideTargets(resolvers: string[]): string[] {
  return [...resolvers.map(outsideURL), YOTO_API];
}

/**
 * The phone's outside check: a bodiless request to each public resolver's own
 * HTTPS address, and to Yoto's API, which this browser already talks to for icons and
 * covers. Any answer at all proves this device reaches the internet. Yoto's address is
 * there because many home routers block HTTPS to the public resolvers (to stop encrypted
 * DNS), which made a working computer say it had no internet. It sends no cookies or
 * referrer, and runs only while Kit & Bard cannot be reached, or when the Status page
 * opens or its Check now is chosen.
 */
export async function reachOutside(resolvers: string[]): Promise<boolean> {
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), PROBE_TIMEOUT);
  try {
    await Promise.any(
      outsideTargets(resolvers).map((url) =>
        fetch(url, {
          method: "HEAD",
          mode: "no-cors",
          cache: "no-store",
          credentials: "omit",
          referrerPolicy: "no-referrer",
          signal: controller.signal,
        }),
      ),
    );
    return true;
  } catch {
    return false;
  } finally {
    clearTimeout(timer);
    controller.abort();
  }
}

function defaultStorage(): Pick<Storage, "getItem" | "setItem"> | null {
  try {
    return globalThis.localStorage;
  } catch {
    return null;
  }
}

interface Cached {
  resolvers: string[];
  away: string;
}

function readCache(storage: MonitorDeps["storage"]): Cached {
  try {
    const value: unknown = JSON.parse(storage?.getItem(CACHE_KEY) ?? "null");
    if (typeof value === "object" && value !== null) {
      const { resolvers, away } = value as Record<string, unknown>;
      if (
        Array.isArray(resolvers) &&
        resolvers.length > 0 &&
        resolvers.length <= 4 &&
        resolvers.every((r) => typeof r === "string" && /^[0-9a-f.:]{2,45}$/i.test(r)) &&
        (away === "home" || away === "vpn")
      )
        return { resolvers: resolvers as string[], away };
    }
  } catch {
    /* a blocked or corrupt store falls back to the defaults */
  }
  return { resolvers: DEFAULT_RESOLVERS, away: "home" };
}

/**
 * Both tracks of the connection notices. The phone track runs here; the server
 * track arrives from /api/v1/system/health and the event stream's health events.
 */
export class ConnectionMonitor {
  phone = $state<PhoneTrack>({ ...INITIAL_PHONE });
  server = $state<HealthReport | null>(null);
  /** The hidden notice's key; cleared when everything is fine again. */
  dismissed = $state("");
  recovered = $state(false);
  retrying = $state(false);
  away = $state("home");
  /** The latest outside check, whether the phone track or the Status page ran it. */
  outside = $state<{ result: Internet; at: number }>({ result: "unknown", at: 0 });
  readonly notice = $derived(noticeFor(this.phone, this.server));
  readonly banner = $derived(
    this.notice && noticeKey(this.notice) !== this.dismissed ? this.notice : null,
  );
  readonly chip = $derived(chipFor(this.phone, this.server));
  #deps: MonitorDeps;
  #resolvers: string[];
  #grace: Timer | undefined;
  #retry: Timer | undefined;
  #recoveredTimer: Timer | undefined;
  #probedAt = 0;
  #troubled = false;

  constructor(deps: Partial<MonitorDeps> = {}) {
    this.#deps = {
      fetchHealth: getHealth,
      probe: reachOutside,
      openStream: () => new EventSource("/api/v1/events"),
      storage: defaultStorage(),
      ...deps,
    };
    const cached = readCache(this.#deps.storage);
    this.#resolvers = cached.resolvers;
    this.away = cached.away;
  }

  start(): () => void {
    const stops: (() => void)[] = [];
    const on = (target: EventTarget, type: string, listener: () => void) => {
      target.addEventListener(type, listener);
      stops.push(() => target.removeEventListener(type, listener));
    };
    on(window, "offline", () => this.#setOnline(false));
    on(window, "online", () => {
      this.#setOnline(true);
      void this.refresh();
    });
    on(document, "visibilitychange", () => {
      if (document.visibilityState === "visible") void this.refresh();
    });
    const info = (navigator as Navigator & { connection?: NetworkInformationLike }).connection;
    if (info) {
      const update = () => {
        this.phone = { ...this.phone, link: linkOf(info.type) };
      };
      update();
      on(info, "change", update);
    }
    this.#setOnline(navigator.onLine);
    void this.refresh();
    const poll = setInterval(() => {
      if (document.visibilityState !== "hidden") void this.refresh();
    }, POLL_EVERY);
    stops.push(
      () => clearInterval(poll),
      () => this.#clearTimers(),
    );
    return () => {
      for (const stop of stops) stop();
    };
  }

  /** Opens the player event stream and listens to it as well (the Players page's stream). */
  stream(): StreamLike {
    const stream = this.#deps.openStream();
    stream.addEventListener("open", () => this.#reached());
    stream.addEventListener("error", () => this.#unreached());
    stream.addEventListener("server-restarting", () => {
      this.phone = { ...this.phone, restarting: true };
      this.#unreached();
      this.#afterChange();
    });
    stream.addEventListener("health", (event) => {
      if (
        !(event instanceof MessageEvent) ||
        typeof event.data !== "string" ||
        event.data.length > 4096
      )
        return;
      try {
        this.#receive(decodeHealth(JSON.parse(event.data)));
      } catch {
        /* the next poll catches up */
      }
    });
    return stream;
  }

  async refresh(): Promise<void> {
    try {
      this.#receive(await this.#deps.fetchHealth());
      this.#reached();
    } catch (error) {
      if (error instanceof Error && error.message === "sign_in_required") {
        this.#deps.onSignInRequired?.();
      }
      // Only a request that never arrived means the server is out of reach; a refusal is an answer.
      if (error instanceof Error && error.message === UNREACHABLE) this.#unreached();
      else this.#reached();
    }
  }

  /** "Try again": asks the server now and, if it still cannot be reached, checks outside again. */
  async retry(): Promise<void> {
    if (this.retrying) return;
    this.retrying = true;
    try {
      await this.refresh();
      if (this.phone.reach !== "ok") {
        clearTimeout(this.#grace);
        this.#grace = undefined;
        await this.#checkOutside();
      }
    } finally {
      this.retrying = false;
    }
  }

  /** The Status page's outside check; one runs at a time. */
  async probeOutside(): Promise<void> {
    if (this.outside.result === "checking") return;
    this.outside = { ...this.outside, result: "checking" };
    const reached = await this.#deps.probe(this.#resolvers);
    this.outside = { result: reached ? "ok" : "failed", at: Date.now() };
  }

  dismiss(): void {
    if (this.notice) this.dismissed = noticeKey(this.notice);
  }

  #setOnline(online: boolean): void {
    if (this.phone.online === online) return;
    this.phone = { ...this.phone, online };
    this.#afterChange();
  }

  #receive(report: HealthReport): void {
    this.server = report;
    const changed = report.away !== this.away || report.resolvers.join() !== this.#resolvers.join();
    this.#resolvers = report.resolvers;
    this.away = report.away;
    if (changed) {
      try {
        this.#deps.storage?.setItem(
          CACHE_KEY,
          JSON.stringify({ resolvers: report.resolvers, away: report.away }),
        );
      } catch {
        /* storage is a convenience */
      }
    }
    this.#afterChange();
  }

  #reached(): void {
    clearTimeout(this.#grace);
    clearTimeout(this.#retry);
    this.#grace = this.#retry = undefined;
    const p = this.phone;
    if (p.reach !== "ok" || p.restarting || p.internet !== "unknown")
      this.phone = { ...p, reach: "ok", internet: "unknown", restarting: false };
    this.#afterChange();
  }

  #unreached(): void {
    if (this.phone.reach !== "ok" || this.#grace) return;
    this.phone = { ...this.phone, reach: "lost" };
    this.#grace = setTimeout(() => {
      this.#grace = undefined;
      void this.#confirm();
    }, GRACE);
  }

  async #confirm(): Promise<void> {
    await this.refresh();
    if (this.phone.reach !== "ok") await this.#checkOutside();
  }

  async #checkOutside(): Promise<void> {
    this.phone = {
      ...this.phone,
      reach: "failing",
      internet: this.phone.internet === "unknown" ? "checking" : this.phone.internet,
    };
    this.#probedAt = Date.now();
    this.outside = { ...this.outside, result: "checking" };
    const reached = await this.#deps.probe(this.#resolvers);
    this.outside = { result: reached ? "ok" : "failed", at: Date.now() };
    if (this.phone.reach !== "failing") return; // Kit & Bard answered meanwhile.
    this.phone = { ...this.phone, internet: reached ? "ok" : "failed" };
    this.#afterChange();
    this.#scheduleRetry();
  }

  #scheduleRetry(): void {
    clearTimeout(this.#retry);
    this.#retry = setTimeout(() => {
      this.#retry = undefined;
      void (async () => {
        await this.refresh();
        if (this.phone.reach === "ok") return;
        if (Date.now() - this.#probedAt >= PROBE_EVERY) await this.#checkOutside();
        else this.#scheduleRetry();
      })();
    }, RETRY_EVERY);
  }

  /** Clears a hidden notice once all is well, and shows "connected again" after real trouble. */
  #afterChange(): void {
    const notice = noticeFor(this.phone, this.server);
    if (notice) {
      this.recovered = false;
      this.#troubled ||= notice.kind !== "checking" && notice.kind !== "restarting";
      return;
    }
    this.dismissed = "";
    if (!this.#troubled) return;
    this.#troubled = false;
    this.recovered = true;
    clearTimeout(this.#recoveredTimer);
    this.#recoveredTimer = setTimeout(() => {
      this.recovered = false;
    }, RECOVERED_FOR);
  }

  #clearTimers(): void {
    for (const timer of [this.#grace, this.#retry, this.#recoveredTimer]) clearTimeout(timer);
    this.#grace = this.#retry = this.#recoveredTimer = undefined;
  }
}
