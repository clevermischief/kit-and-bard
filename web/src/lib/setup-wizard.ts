// The first-run setup guide: it opens by itself until the Yoto account is linked, and
// stays open across the sign-in redirect until the parent finishes it or chooses Set up
// later. What this browser remembers is a convenience only: losing it just shows the guide
// again while the account is unlinked.

export type GuideStep =
  | "players_why"
  | "players_signin"
  | "studio_why"
  | "studio_signin"
  | "https"
  | "timezone"
  | "alerts"
  | "checkin";
export type GuideMemory = "" | "started" | "later" | "done";

const KEY = "kb-setup-guide";
const MEMORIES: readonly GuideMemory[] = ["started", "later", "done"];

export function readMemory(storage: Pick<Storage, "getItem"> | undefined): GuideMemory {
  try {
    const value = storage?.getItem(KEY) ?? "";
    return MEMORIES.find((memory) => memory === value) ?? "";
  } catch {
    return "";
  }
}

export function writeMemory(
  storage: Pick<Storage, "setItem"> | undefined,
  memory: GuideMemory,
): void {
  try {
    storage?.setItem(KEY, memory);
  } catch {
    /* private window or blocked storage: the guide still works */
  }
}

export interface GuideSession {
  players: boolean;
  studioEnabled?: boolean;
  accessible: boolean;
  loading: boolean;
  account: string;
  studio: string;
}

function initialStudioGuide(memory: GuideMemory, session: GuideSession): "open" | "later" | "skip" {
  const studioOn = session.studioEnabled ?? session.studio !== "not_required";
  if (!studioOn) return "skip";
  if (session.studio === "needs_sign_in") return memory === "started" ? "later" : "skip";
  if (memory === "started" && (session.studio === "ok" || session.studio === "not_linked")) {
    return "open";
  }
  return "skip";
}

// A stale "started" must also stay closed in the new tab after the callback succeeds.
export function initialGuide(
  memory: GuideMemory,
  session: GuideSession,
): "open" | "later" | "skip" {
  if (!session.accessible || session.loading) return "skip";
  if (!session.players) return initialStudioGuide(memory, session);
  if (session.account === "needs_sign_in" || session.studio === "needs_sign_in") {
    return memory === "started" ? "later" : "skip";
  }
  if (memory === "started" && session.account === "ok") return "open";
  if (session.account === "not_linked" && (memory === "" || memory === "started")) return "open";
  return "skip";
}

// steps lists the guide's pages. Each sign-in comes first and has a page before it that
// explains why, what Yoto will ask for and the unverified warning; Studio has its own pair when
// that module is on. Studio-only mode skips Players, timezone and alerts.
export function steps(studio: boolean, askTimezone: boolean, players = true): GuideStep[] {
  if (!players) {
    return studio ? ["studio_why", "studio_signin", "https", "checkin"] : ["https", "checkin"];
  }
  return [
    "players_why",
    "players_signin",
    ...(studio ? ["studio_why" as const, "studio_signin" as const] : []),
    "https",
    ...(askTimezone ? ["timezone" as const] : []),
    "alerts",
    "checkin",
  ];
}

export interface GuideLinks {
  players: boolean;
  studio: boolean;
}

// firstStep starts at the first app still to sign in, so the guide resumes there after the
// callback page brings the parent back, and otherwise goes on to the address.
export function firstStep(list: GuideStep[], linked: GuideLinks): GuideStep {
  if (list.includes("players_why") && !linked.players) return "players_why";
  return list.includes("studio_why") && !linked.studio ? "studio_why" : "https";
}

// next and previous move through the list; undefined past either end.
export function next(list: GuideStep[], step: GuideStep): GuideStep | undefined {
  return list[list.indexOf(step) + 1];
}
export function previous(list: GuideStep[], step: GuideStep): GuideStep | undefined {
  const index = list.indexOf(step);
  return index > 0 ? list[index - 1] : undefined;
}

export interface GuideProgress {
  before: boolean;
  step: number;
  total: number;
}

// progress numbers the steps. An explaining page is not a step of its own: it comes before the
// sign-in it explains.
export function progress(list: GuideStep[], step: GuideStep): GuideProgress {
  const numbered = list.filter((item) => !item.endsWith("_why"));
  const before = step.endsWith("_why");
  const current = before ? list[list.indexOf(step) + 1] : step;
  return { before, step: current ? numbered.indexOf(current) + 1 : 0, total: numbered.length };
}

// canContinue: each sign-in holds the guide until its account is linked.
export function canContinue(step: GuideStep | undefined, linked: GuideLinks): boolean {
  if (step === "players_signin") return linked.players;
  if (step === "studio_signin") return linked.studio;
  return step !== undefined;
}
