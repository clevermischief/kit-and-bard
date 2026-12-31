import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { UNREACHABLE } from "./api";
import type { HealthReport } from "./api/types.gen";
import {
  ConnectionMonitor,
  GRACE,
  outsideTargets,
  RECOVERED_FOR,
  RETRY_EVERY,
  type MonitorDeps,
} from "./connection-monitor.svelte";

class FakeStream extends EventTarget {
  close = vi.fn();
}

function report(state = "ok", cause = ""): HealthReport {
  return {
    verdict: { state, cause, detail: "", grant: "", since: 1, checked_at: 2 },
    resolvers: ["9.9.9.9"],
    away: "vpn",
  };
}

interface Harness {
  monitor: ConnectionMonitor;
  deps: MonitorDeps;
  stream: FakeStream;
  stored: Map<string, string>;
}

function harness(health: () => Promise<HealthReport>, outside = true): Harness {
  const stream = new FakeStream();
  const stored = new Map<string, string>();
  const deps: MonitorDeps = {
    fetchHealth: vi.fn(health),
    probe: vi.fn(() => Promise.resolve(outside)),
    openStream: () => stream,
    storage: {
      getItem: (key) => stored.get(key) ?? null,
      setItem: (key, value) => {
        stored.set(key, value);
      },
    },
  };
  return { monitor: new ConnectionMonitor(deps), deps, stream, stored };
}

const unreachable = () => Promise.reject(new Error(UNREACHABLE));

describe("connection monitor", () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  it("takes the server's verdict and remembers what the phone track needs", async () => {
    const { monitor, stored } = harness(() =>
      Promise.resolve(report("problem", "yoto_unreachable")),
    );
    await monitor.refresh();
    expect(monitor.notice?.kind).toBe("yoto_unreachable");
    expect(monitor.away).toBe("vpn");
    expect(JSON.parse(stored.get("kb-connection") ?? "{}")).toEqual({
      resolvers: ["9.9.9.9"],
      away: "vpn",
    });
  });

  it("waits out a blip before it says anything", async () => {
    const h = harness(() => Promise.resolve(report()));
    h.monitor.stream();
    h.stream.dispatchEvent(new Event("error"));
    expect(h.monitor.phone.reach).toBe("lost");
    expect(h.monitor.notice).toBeNull();
    await vi.advanceTimersByTimeAsync(GRACE);
    expect(h.monitor.phone.reach).toBe("ok");
    expect(h.deps.probe).not.toHaveBeenCalled();
  });

  it("tells away from home apart from a broken phone network", async () => {
    const away = harness(unreachable, true);
    away.monitor.stream().dispatchEvent(new Event("error"));
    await vi.advanceTimersByTimeAsync(GRACE);
    expect(away.monitor.notice?.kind).toBe("away");
    expect(away.monitor.chip).toEqual({ phone: "error", server: "unknown" });
    const broken = harness(unreachable, false);
    broken.monitor.stream().dispatchEvent(new Event("error"));
    await vi.advanceTimersByTimeAsync(GRACE);
    expect(broken.monitor.notice?.kind).toBe("phone_network");
  });

  it("tries the cached resolvers and keeps retrying until the server answers", async () => {
    let answer: () => Promise<HealthReport> = unreachable;
    const h = harness(() => answer());
    h.stored.set("kb-connection", JSON.stringify({ resolvers: ["8.8.4.4"], away: "home" }));
    const monitor = new ConnectionMonitor(h.deps);
    monitor.stream();
    h.stream.dispatchEvent(new Event("error"));
    await vi.advanceTimersByTimeAsync(GRACE);
    expect(h.deps.probe).toHaveBeenCalledWith(["8.8.4.4"]);
    answer = () => Promise.resolve(report());
    await vi.advanceTimersByTimeAsync(RETRY_EVERY);
    expect(monitor.notice).toBeNull();
    expect(monitor.recovered).toBe(true);
    await vi.advanceTimersByTimeAsync(RECOVERED_FOR);
    expect(monitor.recovered).toBe(false);
  });
});

describe("connection monitor events", () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  it("treats a refusal as an answer", async () => {
    const h = harness(() => Promise.reject(new Error("request_failed")));
    h.monitor.stream().dispatchEvent(new Event("error"));
    await vi.advanceTimersByTimeAsync(GRACE);
    expect(h.monitor.phone.reach).toBe("ok");
    expect(h.deps.probe).not.toHaveBeenCalled();
  });

  it("shows a restart, then clears it quietly", async () => {
    const h = harness(() => Promise.resolve(report()));
    h.monitor.stream().dispatchEvent(new Event("server-restarting"));
    expect(h.monitor.notice?.kind).toBe("restarting");
    h.stream.dispatchEvent(new Event("open"));
    expect(h.monitor.notice).toBeNull();
    expect(h.monitor.recovered).toBe(false);
  });

  it("takes health events from the stream and ignores malformed ones", () => {
    const h = harness(() => Promise.resolve(report()));
    h.monitor.stream();
    h.stream.dispatchEvent(
      new MessageEvent("health", { data: JSON.stringify(report("problem", "live_link_down")) }),
    );
    expect(h.monitor.notice?.kind).toBe("live_link_down");
    h.stream.dispatchEvent(new MessageEvent("health", { data: "{" }));
    expect(h.monitor.notice?.kind).toBe("live_link_down");
  });

  it("hides one problem until it clears or another appears", async () => {
    let current = report("problem", "yoto_unreachable");
    const h = harness(() => Promise.resolve(current));
    await h.monitor.refresh();
    h.monitor.dismiss();
    expect(h.monitor.dismissed).not.toBe("");
    expect(h.monitor.banner).toBeNull();
    current = report("problem", "internet_down");
    await h.monitor.refresh();
    expect(h.monitor.notice?.kind).toBe("internet_down");
    expect(h.monitor.banner?.kind).toBe("internet_down");
    expect(h.monitor.dismissed).not.toContain("internet_down");
    current = report();
    await h.monitor.refresh();
    expect(h.monitor.dismissed).toBe("");
  });

  it("follows the browser's online signal and connection type", async () => {
    const window = new EventTarget();
    const document = Object.assign(new EventTarget(), { visibilityState: "visible" });
    const connection = Object.assign(new EventTarget(), { type: "cellular" });
    vi.stubGlobal("window", window);
    vi.stubGlobal("document", document);
    vi.stubGlobal("navigator", { onLine: true, connection });
    try {
      const h = harness(() => Promise.resolve(report()));
      const stop = h.monitor.start();
      await vi.advanceTimersByTimeAsync(0);
      expect(h.monitor.phone.link).toBe("cellular");
      window.dispatchEvent(new Event("offline"));
      expect(h.monitor.notice?.kind).toBe("phone_offline");
      window.dispatchEvent(new Event("online"));
      await vi.advanceTimersByTimeAsync(0);
      expect(h.monitor.notice).toBeNull();
      stop();
    } finally {
      vi.unstubAllGlobals();
    }
  });
});

describe("connection monitor outside checks", () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  it("runs the Status page's outside check once at a time and keeps its answer", async () => {
    const h = harness(() => Promise.resolve(report()), false);
    const first = h.monitor.probeOutside();
    expect(h.monitor.outside.result).toBe("checking");
    await h.monitor.probeOutside();
    await first;
    expect(h.deps.probe).toHaveBeenCalledTimes(1);
    expect(h.monitor.outside.result).toBe("failed");
    expect(h.monitor.outside.at).toBeGreaterThan(0);
    expect(h.monitor.notice).toBeNull();
  });

  it("shares the phone track's outside check with the Status page", async () => {
    const h = harness(unreachable, true);
    h.monitor.stream().dispatchEvent(new Event("error"));
    await vi.advanceTimersByTimeAsync(GRACE);
    expect(h.monitor.outside.result).toBe("ok");
  });
});

describe("outside check targets", () => {
  it("asks Yoto too, as routers often block the resolvers' own addresses", () => {
    expect(outsideTargets(["1.1.1.1", "2606:4700::1111"])).toEqual([
      "https://1.1.1.1/",
      "https://[2606:4700::1111]/",
      "https://api.yotoplay.com/",
    ]);
  });
});

it("asks to recheck local access only when a health check reports a missing session", async () => {
  const recheck = vi.fn();
  const monitor = new ConnectionMonitor({ onSignInRequired: recheck, storage: null });
  const reply = (error: string, status: number) => Response.json({ error }, { status });
  vi.stubGlobal(
    "fetch",
    vi
      .fn()
      .mockResolvedValueOnce(reply("api_key_required", 403))
      .mockResolvedValueOnce(reply("studio_sign_in_required", 401))
      .mockResolvedValueOnce(reply("sign_in_required", 401)),
  );
  try {
    await monitor.refresh();
    await monitor.refresh();
    expect(recheck).not.toHaveBeenCalled();
    await monitor.refresh();
    expect(recheck).toHaveBeenCalledTimes(1);
  } finally {
    vi.unstubAllGlobals();
  }
});
