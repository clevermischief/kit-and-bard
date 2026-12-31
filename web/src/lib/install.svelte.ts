import { getContext, setContext } from "svelte";

// Installing Kit & Bard as an app. Chromium browsers offer their own install dialog
// through the beforeinstallprompt event; Settings keeps it for its Install app button, which
// also stops the browser's automatic install bar, so nothing pops up on the main pages.
// iPhone and iPad have no such event: Share, then Add to Home Screen. Inside the installed
// app (display-mode standalone) nothing is offered.

/** How this browser can install the app; standalone means it already runs installed. */
export type InstallWay = "standalone" | "installed" | "prompt" | "apple" | "menu" | "no_https";

export interface InstallEnvironment {
  secure: boolean;
  standalone: boolean;
  appleMobile: boolean;
}

export function installWay(
  env: InstallEnvironment,
  prompt: boolean,
  installed: boolean,
): InstallWay {
  if (env.standalone) return "standalone";
  if (installed) return "installed";
  if (!env.secure) return "no_https";
  if (prompt) return "prompt";
  if (env.appleMobile) return "apple";
  return "menu";
}

interface PromptEvent extends Event {
  prompt(): Promise<void>;
  readonly userChoice: Promise<{ outcome: string }>;
}

function isPromptEvent(event: Event): event is PromptEvent {
  return "prompt" in event && typeof event.prompt === "function" && "userChoice" in event;
}

export class InstallHelper {
  /** The browser offers its install dialog now. */
  prompt = $state(false);
  /** Installed from this tab during this visit. */
  installed = $state(false);
  busy = $state(false);
  #event: PromptEvent | null = null;

  /** Listens from the app's start, since the browser may offer before Settings opens. */
  start(target: EventTarget = window): () => void {
    const offer = (event: Event) => {
      if (!isPromptEvent(event)) return;
      event.preventDefault();
      this.#event = event;
      this.prompt = true;
    };
    const done = () => {
      this.#event = null;
      this.prompt = false;
      this.installed = true;
    };
    target.addEventListener("beforeinstallprompt", offer);
    target.addEventListener("appinstalled", done);
    return () => {
      target.removeEventListener("beforeinstallprompt", offer);
      target.removeEventListener("appinstalled", done);
    };
  }

  /** Opens the browser's own install dialog. The event works once; a refusal waits for the browser's next offer. */
  async install(): Promise<void> {
    const event = this.#event;
    if (!event || this.busy) return;
    this.busy = true;
    this.#event = null;
    try {
      await event.prompt();
      const { outcome } = await event.userChoice;
      if (outcome === "accepted") this.installed = true;
    } catch {
      // The browser withdrew the offer; the card falls back to its menu hint.
    } finally {
      this.prompt = false;
      this.busy = false;
    }
  }
}

const KEY = Symbol("install");

/** App.svelte owns the one helper; Settings shows it. */
export function setInstall(helper: InstallHelper): void {
  setContext(KEY, helper);
}
export function getInstall(): InstallHelper | undefined {
  return getContext<InstallHelper | undefined>(KEY);
}
