export type AppTab =
  "studio" | "pixel" | "players" | "library" | "routines" | "activity" | "status" | "settings";

/** Studio's pages: the builder and Pixel Lab. */
export const STUDIO_TABS: readonly AppTab[] = ["studio", "pixel"];

/** The pages the bottom bar (phone) or top tabs show. Settings is the header's gear in
 * every mode. With both modules, Studio is one entry and Pixel Lab is reached inside it. */
export function navTabs(players: boolean, studio: boolean): AppTab[] {
  const playerTabs: AppTab[] = players ? ["players", "library", "routines", "activity"] : [];
  if (players && studio) return [...playerTabs, "studio"];
  return studio ? ["studio", "pixel"] : playerTabs;
}

/** The nav entry that is highlighted for a page: Pixel Lab sits under Studio when both modules run. */
export function navOwner(tab: AppTab, players: boolean, studio: boolean): AppTab {
  if (tab === "pixel" && players && studio) return "studio";
  return tab === "status" ? "settings" : tab;
}

// Every page has a real address: "/players", "/players/<id>", "/activity/battery",
// "/settings/status". The app is still one page: the server answers each of these paths with it,
// and moving between pages changes the address through the History API, not by loading anew.

/** The address on screen: the path and its "?" part. */
export function here(): string {
  return location.pathname + location.search;
}

/** Opens an address inside the app: a new Back step, or none with replace. Pages listen for
 *  popstate, which this sends as Back and Forward do. A new step may carry a mark of the
 *  page's own (state), which a step that is replaced keeps. */
export function go(address: string, replace = false, state: unknown = null): void {
  if (address !== here()) {
    if (replace) history.replaceState(history.state, "", address);
    else history.pushState(state, "", address);
  }
  window.dispatchEvent(new PopStateEvent("popstate", { state: history.state }));
}

/** Whether a click on a link should stay in the app: a plain click on a link to one of its pages. */
export function inAppLink(event: MouseEvent, link: HTMLAnchorElement): boolean {
  if (
    event.defaultPrevented ||
    event.button !== 0 ||
    event.metaKey ||
    event.ctrlKey ||
    event.shiftKey ||
    event.altKey
  )
    return false;
  if (
    (link.target && link.target !== "_self") ||
    link.hasAttribute("download") ||
    link.origin !== location.origin
  )
    return false;
  return tabFromPath(link.pathname) !== null;
}

// tabFromPath ignores anything after "?", which a page may use for what it shows.
export function tabFromPath(address: string): AppTab | null {
  switch (pageOf(address)) {
    case "/studio":
      return "studio";
    case "/studio/pixel":
      return "pixel";
    case "/players":
      return "players";
    case "/library":
      return "library";
    case "/routines":
      return "routines";
    case "/activity":
      return "activity";
    case "/settings/status":
      return "status";
    case "/settings":
      return "settings";
    // Activity's tabs have their own addresses, such as "/activity/battery".
    default:
      return settingsSection(address)
        ? "settings"
        : playerFromPath(address)
          ? "players"
          : pageOf(address).startsWith("/activity/")
            ? "activity"
            : null;
  }
}

/** The address without its "?" part, and without a trailing "/". */
function pageOf(address: string): string {
  const page = address.split("?")[0] ?? "";
  return page.length > 1 ? page.replace(/\/+$/, "") : page;
}

/** The player an address such as "/players/<id>" opens on its own page, or "". */
export function playerFromPath(address: string): string {
  const page = pageOf(address);
  if (!page.startsWith("/players/")) return "";
  let id: string;
  try {
    id = decodeURIComponent(page.slice("/players/".length));
  } catch {
    return "";
  }
  // The server's own rule for player IDs, plus no control characters.
  return id.length > 0 && id.length <= 128 && !/[/+#?]/.test(id) && [...id].every((c) => c >= " ")
    ? id
    : "";
}

/** The address of one player's page. */
export function pathForPlayer(id: string): string {
  return `/players/${encodeURIComponent(id)}`;
}

export function pathForTab(tab: AppTab): string {
  if (tab === "pixel") return "/studio/pixel";
  return tab === "status" ? "/settings/status" : `/${tab}`;
}

/** Settings' own pages: a short list on /settings, one page per row. */
export const SETTINGS_SECTIONS = [
  "household",
  "players",
  "keys",
  "commands",
  "alerts",
  "account",
  "server",
  "privacy",
  "data",
  "files",
  "services",
  "language",
] as const;
export type SettingsSection = (typeof SETTINGS_SECTIONS)[number];

/** The Settings page an address such as "/settings/players" opens, or null for the list. */
export function settingsSection(address: string): SettingsSection | null {
  const page = pageOf(address);
  if (!page.startsWith("/settings/")) return null;
  // Settings > Jukebox became Settings > API keys; old links still land there.
  const name = page.slice("/settings/".length).replace(/^jukeboxes$/, "keys");
  return SETTINGS_SECTIONS.find((section) => section === name) ?? null;
}

/** The address with one "?name=value" parameter set, or removed when value is "". */
export function withParam(address: string, name: string, value: string): string {
  const [page = "", query = ""] = address.split("?");
  const params = new URLSearchParams(query);
  if (value) params.set(name, value);
  else params.delete(name);
  const rest = params.toString();
  return rest ? `${page}?${rest}` : page;
}

/** The value of one "?name=value" parameter of the address, or "". */
export function addressParam(address: string, name: string): string {
  const query = address.split("?")[1] ?? "";
  return new URLSearchParams(query).get(name) ?? "";
}

export function moduleTab(
  address: string,
  players: boolean,
  studio: boolean,
  linked: boolean,
  accessible: boolean,
): AppTab {
  if (!accessible) return "settings";
  const tab = tabFromPath(address);
  if (tab === "settings") return tab;
  if (tab && STUDIO_TABS.includes(tab)) {
    if (studio) return tab;
  } else if (tab && players) return tab;
  return players ? (linked ? "players" : "settings") : studio ? "studio" : "settings";
}
