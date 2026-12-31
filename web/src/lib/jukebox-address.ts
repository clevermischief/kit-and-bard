// What a jukebox page reads from its own address: its key, and the
// options a dashboard can add to fit the page to its screen. Anything unknown is ignored.
import { THEMES, type Theme } from "./theme";

/** The key in /jukebox/<key>, or "" when the address holds none. New keys start with kb_. */
export function pageSecret(pathname: string): string {
  const match = /^\/jukebox\/((?:kb_)?[A-Za-z0-9_-]{43})\/?$/.exec(pathname);
  return match?.[1] ?? "";
}

/** The theme a dashboard asked for in the address (?theme=system, light, dark or dim), or "". */
export function pageTheme(search: string): Theme | "" {
  const theme = new URLSearchParams(search).get("theme");
  return THEMES.find((name) => name === theme) ?? "";
}

/** ?shift=N moves the players N pixels to the right (down, in columns), clear of something a
 *  dashboard lays over the page's top-left corner; whole pixels from 0 to 600, anything else is 0. */
export function pageShift(search: string): number {
  const shift = new URLSearchParams(search).get("shift") ?? "";
  return /^\d{1,3}$/.test(shift) && Number(shift) <= 600 ? Number(shift) : 0;
}

/** ?arrows=on puts big up and down arrows beside the cards, for a touch screen where
 *  dragging is hard. */
export function pageArrows(search: string): boolean {
  return ["on", "1", "true", "yes"].includes(new URLSearchParams(search).get("arrows") ?? "");
}

/** How the page is laid out: "columns" puts the players, the playing card and the cards side
 *  by side; compact opens the library separately at any size. */
export type PageLayout = "" | "columns" | "compact";
export function pageLayout(search: string): PageLayout {
  const layout = new URLSearchParams(search).get("layout");
  return layout === "columns" || layout === "compact" ? layout : "";
}
