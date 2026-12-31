// Which Activity tab shows and what each tab has chosen. Each tab keeps its own player or
// child while the parent moves between tabs, and the address always says what is on screen.
import {
  activityRoute,
  pathForActivity,
  showActivity,
  type ActivityRoute,
  type ActivityView,
} from "./activity-route";
import { here } from "./navigation";

type Choice = { player: string; child: string };

export class ActivityNav {
  route = $state<ActivityRoute>(activityRoute(here()));
  /** Changes when a link opens a tab afresh, so the tab can start again from the address. */
  visit = $state(0);
  choices = $state<Record<ActivityView, Choice>>({
    listening: { player: "", child: "" },
    stats: { player: "", child: "" },
    heard: { player: "", child: "" },
    battery: { player: "", child: "" },
  });

  constructor() {
    this.choices[this.route.view] = { player: this.route.player, child: this.route.child };
  }

  get view(): ActivityView {
    return this.route.view;
  }

  /** The address of a tab as the parent left it. Battery opens on every player again, as it
   *  does when the parent comes back from another page; a player's page
   *  still links to its own battery chart. */
  href(view: ActivityView): string {
    return pathForActivity(
      view === "battery" ? { view, player: "", child: "" } : { view, ...this.choices[view] },
    );
  }

  /** Opens a tab without a new Back step (Stats opening a day in Listening). */
  open(view: ActivityView): void {
    if (view === this.route.view) return;
    this.route = { view, ...this.choices[view] };
    showActivity(this.route);
  }

  /** A tab reports what it now shows. */
  chosen(view: ActivityView, player: string, child = ""): void {
    this.choices[view] = { player, child };
    if (view === this.route.view) showActivity({ view, player, child });
  }

  /** Follows the address after a link or Back; true when it asks for something new. */
  follow(address: string): boolean {
    const next = activityRoute(address);
    const was = this.route;
    if (next.view === was.view && next.player === was.player && next.child === was.child)
      return false;
    const kept = this.choices[next.view];
    // A tab link carries the tab's own choice; only a different one starts the tab again.
    const fresh = next.player !== kept.player || next.child !== kept.child;
    this.choices[next.view] = { player: next.player, child: next.child };
    this.route = next;
    if (fresh) this.visit++;
    return fresh;
  }
}
