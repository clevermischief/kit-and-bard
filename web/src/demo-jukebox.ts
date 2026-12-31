// Entry point for demo.kitandbard.com/jukebox/demo: mounts the real Jukebox UI over synthetic fixtures.
import "@fontsource-variable/inter";
import "@fontsource-variable/plus-jakarta-sans";
import "./jukebox.css";

import { mount } from "svelte";
import JukeboxPage from "./lib/components/JukeboxPage.svelte";
import { installDemoTransport } from "./lib/demo/runtime";
import { pageArrows, pageLayout, pageSecret, pageTheme } from "./lib/jukebox-address";

installDemoTransport();

const target = document.getElementById("jukebox");
if (!target) throw new Error("missing #jukebox");

const address = pageTheme(globalThis.location.search);
if (address && address !== "system") document.documentElement.dataset.theme = address;

mount(JukeboxPage, {
  target,
  props: {
    secret: pageSecret(globalThis.location.pathname) || "demo",
    address,
    arrows: pageArrows(globalThis.location.search),
    layout: pageLayout(globalThis.location.search),
  },
});
