// Entry point for studio.kitandbard.com: mounts the real Studio UI over IndexedDB + OPFS.
import "@fontsource-variable/inter";
import "@fontsource-variable/plus-jakarta-sans";
import "./app.css";

import { mount } from "svelte";
import App from "./App.svelte";
import HostedModeBanner from "./lib/components/HostedModeBanner.svelte";
import { readBoot } from "./lib/boot";
import { installHostedStudioTransport } from "./lib/hosted-studio/runtime";
import { applyTextSize, loadTextSize } from "./lib/text-size";
import { loadTheme, syncThemeColor } from "./lib/theme";

const runtime = installHostedStudioTransport();

async function prepare() {
  try {
    await runtime.state.store.ready();
    const worker = navigator.serviceWorker;
    await worker.register("/studio-sw.js", { scope: "/", type: "module" });
    await worker.ready;
    if (!worker.controller)
      await new Promise<void>((resolve) => {
        worker.addEventListener("controllerchange", () => resolve(), { once: true });
      });
    syncThemeColor(document, loadTheme(globalThis.localStorage));
    applyTextSize(document.documentElement, loadTextSize(globalThis.localStorage));
    return true;
  } catch {
    return false;
  }
}

async function start() {
  const ready = await Promise.race([
    prepare(),
    new Promise<false>((resolve) => setTimeout(() => resolve(false), 15000)),
  ]);
  const bannerTarget = document.getElementById("hosted-banner");
  if (bannerTarget)
    mount(HostedModeBanner, {
      target: bannerTarget,
      props: {
        mode: "studio",
        studio: runtime.state,
        ready,
        onsample: async () => {
          await runtime.state.exclusive(() => runtime.state.addSampleStoryClip());
        },
      },
    });
  if (!ready) return;
  if (location.pathname === "/" || location.pathname === "/studio-hosted.html") {
    history.replaceState(null, "", "/studio");
  }
  const target = document.getElementById("app");
  if (!target) throw new Error("missing #app");
  mount(App, { target, props: { boot: readBoot(document) } });
}
void start();
