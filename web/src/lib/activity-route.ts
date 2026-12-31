// Activity's addresses: one per tab, with the player or child it shows.
//   /activity                        Listening (also /activity/listening)
//   /activity/stats?child=ellie      Stats for one child, or ?player=<id>
//   /activity/who-listened?child=ellie
//   /activity/battery?player=<id>    one player's battery; no player shows them all
// A child's name in the address reaches only the household's own server.
import { addressParam, here } from "./navigation";

export const ACTIVITY_VIEWS = ["listening", "stats", "heard", "battery"] as const;
export type ActivityView = (typeof ACTIVITY_VIEWS)[number];

const PATHS: Record<ActivityView, string> = {
  listening: "listening",
  stats: "stats",
  heard: "who-listened",
  battery: "battery",
};

export interface ActivityRoute {
  view: ActivityView;
  player: string;
  child: string;
}

/** The address without its "?" part or a trailing "/". */
const page = (address: string) => (address.split("?")[0] ?? "").replace(/(.)\/+$/, "$1");

export function isActivityPath(address: string): boolean {
  const p = page(address);
  return p === "/activity" || p.startsWith("/activity/");
}

/** Where an Activity address points. */
export function activityRoute(address: string): ActivityRoute {
  const rest = page(address).slice("/activity/".length);
  const named = isActivityPath(address)
    ? ACTIVITY_VIEWS.find((view) => PATHS[view] === rest)
    : undefined;
  return {
    view: named ?? "listening",
    player: addressParam(address, "player"),
    child: addressParam(address, "child"),
  };
}

/** The address of one Activity tab, keeping only the choices that tab uses. */
export function pathForActivity(route: Partial<ActivityRoute> & { view: ActivityView }): string {
  const params = new URLSearchParams();
  if (route.child && (route.view === "stats" || route.view === "heard"))
    params.set("child", route.child);
  else if (route.player && route.view !== "heard") params.set("player", route.player);
  const base = route.view === "listening" ? "/activity" : `/activity/${PATHS[route.view]}`;
  const query = params.toString();
  return query ? `${base}?${query}` : base;
}

/** A child's name as it reads in an address: lower case, words joined by "-". */
export function childSlug(name: string): string {
  return name
    .normalize("NFKD")
    .replace(/\p{M}/gu, "")
    .toLowerCase()
    .replace(/[^\p{L}\p{N}]+/gu, "-")
    .replace(/^-|-$/g, "");
}

/** The child an address names, by name or by number; 0 when none matches. */
export function childFromSlug(
  slug: string,
  children: readonly { id: number; name: string }[],
): number {
  if (!slug) return 0;
  const byName = children.find((child) => childSlug(child.name) === slug);
  if (byName) return byName.id;
  const id = Number(slug);
  return Number.isSafeInteger(id) && children.some((child) => child.id === id) ? id : 0;
}

/** Shows an Activity address without adding a Back step or reloading the page. */
export function showActivity(route: Partial<ActivityRoute> & { view: ActivityView }): void {
  const address = pathForActivity(route);
  if (here() !== address) history.replaceState(history.state, "", address);
}
