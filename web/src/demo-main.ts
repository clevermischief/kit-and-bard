// Entry point for demo.kitandbard.com: mounts the real Players UI over synthetic browser fixtures.
import "@fontsource-variable/inter";
import "@fontsource-variable/plus-jakarta-sans";
import "./app.css";

import { mount } from "svelte";
import App from "./App.svelte";
import HostedModeBanner from "./lib/components/HostedModeBanner.svelte";
import { readBoot } from "./lib/boot";
import { installDemoTransport } from "./lib/demo/runtime";
import { applyTextSize, loadTextSize } from "./lib/text-size";
import { loadTheme, syncThemeColor } from "./lib/theme";

const runtime = installDemoTransport();

syncThemeColor(document, loadTheme(globalThis.localStorage));
applyTextSize(document.documentElement, loadTextSize(globalThis.localStorage));

const bannerTarget = document.getElementById("hosted-banner");
if (bannerTarget) {
  mount(HostedModeBanner, {
    target: bannerTarget,
    props: {
      mode: "demo",
      onreset: () => {
        runtime.reset();
        location.replace("/players");
      },
    },
  });
}

if (location.pathname === "/" || location.pathname === "/demo.html") {
  history.replaceState(null, "", "/players");
}

const target = document.getElementById("app");
if (!target) throw new Error("missing #app");
mount(App, { target, props: { boot: readBoot(document) } });
