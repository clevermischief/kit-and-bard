import "@fontsource-variable/inter";
import "@fontsource-variable/plus-jakarta-sans";
import "./app.css";

import { mount } from "svelte";
import App from "./App.svelte";
import { readBoot } from "./lib/boot";
import { loadTheme, syncThemeColor } from "./lib/theme";
import { applyTextSize, loadTextSize } from "./lib/text-size";

const target = document.getElementById("app");
if (!target) throw new Error("missing #app");

syncThemeColor(document, loadTheme(globalThis.localStorage));
applyTextSize(document.documentElement, loadTextSize(globalThis.localStorage));

if (location.pathname === "/scan-cards") {
  if (!readBoot(document).modules.includes("players")) location.replace("/");
  else
    void import("./lib/components/ScannerPage.svelte").then(({ default: ScannerPage }) =>
      mount(ScannerPage, { target }),
    );
} else {
  mount(App, { target, props: { boot: readBoot(document) } });
}

// The service worker keeps the app shell, so the app still opens and explains itself when the
// server cannot be reached. Registering it asks for nothing; alerts still need opting in.
if (import.meta.env.PROD && "serviceWorker" in navigator) {
  navigator.serviceWorker.register("/sw.js", { scope: "/" }).catch(() => {
    /* an insecure address works without it */
  });
}
