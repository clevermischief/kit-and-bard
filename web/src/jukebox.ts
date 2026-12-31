// The jukebox page's entry. It shares the design tokens and components with
// the dashboard but none of its state: no session, no service worker, no stored settings
// beyond this screen's player, sort and look.
import "@fontsource-variable/inter";
import "@fontsource-variable/plus-jakarta-sans";
import "./jukebox.css";

import { mount } from "svelte";
import JukeboxPage from "./lib/components/JukeboxPage.svelte";
import { pageArrows, pageLayout, pageSecret, pageShift, pageTheme } from "./lib/jukebox-address";
import { pageDebug, showInputDebug } from "./lib/jukebox-debug";
import { installTapFallback } from "./lib/tap-fallback";

const target = document.getElementById("jukebox");
if (!target) throw new Error("missing #jukebox");

// A dashboard can ask for a theme in the address (?theme=dark, light, dim or system), for
// example a dim wall panel at night. It wins over the screen's own choice and the parent's
// default, and is applied before the first paint.
const address = pageTheme(globalThis.location.search);
if (address && address !== "system") document.documentElement.dataset.theme = address;

// ?shift=N moves the players right (down in columns), clear of a dashboard's own button over
// the corner.
const shift = pageShift(globalThis.location.search);
if (shift > 0) document.documentElement.style.setProperty("--players-shift", `${shift}px`);

// Some kiosk browsers (Cog on a Raspberry Pi) send a finger as mouse down and up but never a
// click; the page then clicks the control itself.
installTapFallback(document);

// ?debug=input lists the events the screen receives, for a kiosk that ignores touches.
if (pageDebug(globalThis.location.search)) showInputDebug(document);

mount(JukeboxPage, {
  target,
  props: {
    secret: pageSecret(globalThis.location.pathname),
    address,
    arrows: pageArrows(globalThis.location.search),
    layout: pageLayout(globalThis.location.search),
  },
});
