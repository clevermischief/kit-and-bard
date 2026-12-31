// What Studio shows is in its address, so the phone's Back closes a draft or a panel
// and stays inside Studio: "/studio?draft=7", "/studio?draft=new", "/studio?show=icons".
import { addressParam, go, here } from "./navigation";

export const STUDIO_PANELS = ["icons", "files", "cards"] as const;
export type StudioPanel = (typeof STUDIO_PANELS)[number];

/** What a Studio address opens: the first page, a draft (0 for a card not saved yet) or a panel. */
export type StudioView =
  { kind: "home" } | { kind: "draft"; id: number } | { kind: "panel"; panel: StudioPanel };

const HOME = "/studio";

/** Reads a Studio address. Anything it does not know is the first page. */
export function studioView(address: string): StudioView {
  const draft = addressParam(address, "draft");
  if (draft === "new") return { kind: "draft", id: 0 };
  if (/^[1-9][0-9]{0,15}$/.test(draft)) {
    const id = Number(draft);
    if (Number.isSafeInteger(id)) return { kind: "draft", id };
  }
  const panel = STUDIO_PANELS.find((name) => name === addressParam(address, "show"));
  return panel ? { kind: "panel", panel } : { kind: "home" };
}

/** The address of a Studio view. */
export function studioAddress(view: StudioView): string {
  if (view.kind === "draft") return `${HOME}?draft=${view.id === 0 ? "new" : view.id}`;
  return view.kind === "panel" ? `${HOME}?show=${view.panel}` : HOME;
}

// A step Studio added itself carries this mark, so closing it can take the step back.
const STEP = "kbStudioStep";

function isStep(state: unknown): boolean {
  return typeof state === "object" && state !== null && STEP in state;
}

/** Opens a view as a new Back step, or in place of the one showing. */
export function openStudio(view: StudioView, replace = false): void {
  go(studioAddress(view), replace, { [STEP]: true });
}

/** Closes what is open. A step Studio added is taken back, so Back does not open it again;
 *  an address reached another way, such as a reload or a link, is replaced by the first page. */
export function leaveStudioView(): void {
  if (studioView(here()).kind === "home") return;
  if (isStep(history.state)) history.back();
  else go(HOME, true);
}
