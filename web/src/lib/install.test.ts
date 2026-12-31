import { describe, expect, it, vi } from "vitest";
import { InstallHelper, installWay, type InstallEnvironment } from "./install.svelte";

const browser: InstallEnvironment = { secure: true, standalone: false, appleMobile: false };

function offer(
  outcome: string,
  prompt = vi.fn(() => Promise.resolve()),
): Event & { prompt: () => Promise<void> } {
  return Object.assign(new Event("beforeinstallprompt", { cancelable: true }), {
    prompt,
    userChoice: Promise.resolve({ outcome }),
  });
}

describe("install help", () => {
  it("offers nothing inside the installed app, and the HTTPS note on a plain address", () => {
    expect(installWay({ ...browser, standalone: true }, true, false)).toBe("standalone");
    expect(installWay({ ...browser, secure: false }, false, false)).toBe("no_https");
    expect(installWay({ ...browser, secure: false, appleMobile: true }, false, false)).toBe(
      "no_https",
    );
  });

  it("prefers the browser's own dialog, then the Home Screen steps, then the menu", () => {
    expect(installWay(browser, true, false)).toBe("prompt");
    expect(installWay({ ...browser, appleMobile: true }, false, false)).toBe("apple");
    expect(installWay(browser, false, false)).toBe("menu");
    expect(installWay(browser, false, true)).toBe("installed");
  });

  it("keeps the browser's offer instead of its automatic bar, and uses it once", async () => {
    const target = new EventTarget();
    const helper = new InstallHelper();
    const stop = helper.start(target);
    const event = offer("accepted");
    target.dispatchEvent(event);
    expect(event.defaultPrevented).toBe(true);
    expect(helper.prompt).toBe(true);
    await helper.install();
    expect(event.prompt).toHaveBeenCalledTimes(1);
    expect(helper.installed).toBe(true);
    expect(helper.prompt).toBe(false);
    await helper.install();
    expect(event.prompt).toHaveBeenCalledTimes(1);
    stop();
  });

  it("waits for the browser's next offer after a refusal, and hears an install from the menu", async () => {
    const target = new EventTarget();
    const helper = new InstallHelper();
    const stop = helper.start(target);
    target.dispatchEvent(offer("dismissed"));
    await helper.install();
    expect(helper.installed).toBe(false);
    expect(helper.prompt).toBe(false);
    target.dispatchEvent(new Event("beforeinstallprompt"));
    expect(helper.prompt).toBe(false);
    target.dispatchEvent(new Event("appinstalled"));
    expect(helper.installed).toBe(true);
    stop();
  });

  it("falls back quietly when the browser withdraws its offer", async () => {
    const target = new EventTarget();
    const helper = new InstallHelper();
    const stop = helper.start(target);
    target.dispatchEvent(
      offer(
        "accepted",
        vi.fn(() => Promise.reject(new Error("gone"))),
      ),
    );
    await helper.install();
    expect(helper.prompt).toBe(false);
    expect(helper.busy).toBe(false);
    expect(helper.installed).toBe(false);
    stop();
  });
});
