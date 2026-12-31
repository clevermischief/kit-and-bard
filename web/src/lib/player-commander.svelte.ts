// One player's command state, shared by the collapsed phone row and the full controls so both
// show the same pending and confirmed state. Create it during component initialisation: the
// observation effect belongs to that component.
//
// Commands are sent in order without waiting for the player to report. Up to MAX_TRACKED wait
// for confirmation at once; one that the player does not report within CONFIRM_MS means the
// player is not responding, and the adult is asked to check it.
import type { PlayerView } from "./api/types.gen";
import {
  controlEnabled,
  controlObserved,
  pendingControl,
  sendPlayerControl,
  PlayerCommandError,
} from "./player-controls";
import type {
  ControlAction,
  ControlParameters,
  CommandFailure,
  PendingControl,
} from "./player-controls";
import { isNavigation, sendNavigation, PlayerNavigationError } from "./player-navigation";

export type CommandStatus = "" | "sending" | "waiting" | "observed" | "light_sent";
export const MAX_TRACKED = 5;
const CONFIRM_MS = 8000;

export class PlayerCommander {
  tracked = $state<PendingControl[]>([]);
  status = $state<CommandStatus>("");
  failure = $state<CommandFailure | "">("");
  /** True when MAX_TRACKED commands are still waiting; further taps are refused until one registers. */
  readonly locked = $derived(this.tracked.length >= MAX_TRACKED);
  #player: () => PlayerView;
  #sequence = 0;
  #queue: Promise<void> = Promise.resolve();
  // Timers and requests are bookkeeping, not displayed state.
  #deadlines: { id: number; timer: ReturnType<typeof setTimeout> }[] = [];
  #clear: ReturnType<typeof setTimeout> | undefined;
  #requests: AbortController[] = [];

  constructor(player: () => PlayerView) {
    this.#player = player;
    $effect(() => {
      const current = this.#player();
      if (this.tracked.length === 0) return;
      if (!current.can_refresh) {
        this.#forgetAll();
        this.failure = "unavailable";
        return;
      }
      const done = this.tracked.filter((pending) => controlObserved(current, pending));
      if (done.length > 0) this.#observed(done.map((pending) => pending.id));
    });
    $effect(() => () => this.destroy());
  }

  isPending(action: ControlAction, seconds?: number): boolean {
    return this.tracked.some(
      (pending) =>
        pending.action === action && (seconds === undefined || pending.seconds === seconds),
    );
  }

  enabled(action: ControlAction): boolean {
    return !this.locked && controlEnabled(this.#effective(), action);
  }

  send(action: ControlAction, parameters: ControlParameters = {}): Promise<void> {
    const player = this.#effective();
    if (this.locked || !controlEnabled(player, action)) return Promise.resolve();
    const pending = pendingControl(player, action, ++this.#sequence, parameters);
    clearTimeout(this.#clear);
    this.tracked = [...this.tracked, pending];
    this.status = "sending";
    this.failure = "";
    // Requests leave in tap order, each with the revision current when it is sent.
    const run = this.#queue.then(() => this.#dispatch(pending.id, action, parameters));
    this.#queue = run.catch(() => undefined);
    return run;
  }

  dismiss(): void {
    this.failure = "";
  }

  destroy(): void {
    for (const deadline of this.#deadlines) clearTimeout(deadline.timer);
    this.#deadlines = [];
    clearTimeout(this.#clear);
    for (const request of this.#requests) request.abort();
  }

  // Volume taps waiting for a report build on the last requested step, matching the server.
  #effective(): PlayerView {
    const player = this.#player();
    const last = this.tracked.findLast(
      (pending) =>
        pending.targetStep !== null &&
        (pending.action === "volume_up" || pending.action === "volume_down"),
    );
    return last && player.volume_step !== null
      ? { ...player, volume_step: last.targetStep }
      : player;
  }

  async #dispatch(id: number, action: ControlAction, parameters: ControlParameters): Promise<void> {
    if (!this.tracked.some((pending) => pending.id === id)) return;
    const controller = new AbortController();
    this.#requests.push(controller);
    const networkDeadline = setTimeout(
      () => controller.abort(),
      isNavigation(action) ? 55000 : 6000,
    );
    try {
      const player = this.#player();
      if (!isNavigation(action))
        await sendPlayerControl(player, action, controller.signal, parameters);
      else {
        const navigation = await sendNavigation(
          player,
          action,
          controller.signal,
          parameters.seconds,
        );
        this.tracked = this.tracked.map((pending) =>
          pending.id === id ? { ...pending, navigation } : pending,
        );
      }
      if (!this.tracked.some((pending) => pending.id === id)) return;
      if (action === "night_light") {
        this.#forget(id);
        this.#finish("light_sent");
        return;
      }
      if (this.status === "sending" && this.tracked.every((pending) => pending.id <= id))
        this.status = "waiting";
      this.#deadlines.push({ id, timer: setTimeout(() => this.#unconfirmed(id), CONFIRM_MS) });
    } catch (error) {
      if (!this.tracked.some((pending) => pending.id === id)) return;
      this.#forget(id);
      this.failure =
        error instanceof PlayerCommandError || error instanceof PlayerNavigationError
          ? error.kind
          : "unresponsive";
      if (this.tracked.length === 0) this.status = "";
    } finally {
      clearTimeout(networkDeadline);
      this.#requests = this.#requests.filter((request) => request !== controller);
    }
  }

  #observed(ids: number[]) {
    for (const id of ids) this.#forget(id);
    this.failure = "";
    if (this.tracked.length === 0) this.#finish("observed");
  }

  // The player did not report this command: it is not responding, so stop tracking the rest.
  #unconfirmed(id: number) {
    if (!this.tracked.some((pending) => pending.id === id)) return;
    this.#forgetAll();
    this.status = "";
    this.failure = "unresponsive";
  }

  #forget(id: number) {
    for (const deadline of this.#deadlines) if (deadline.id === id) clearTimeout(deadline.timer);
    this.#deadlines = this.#deadlines.filter((deadline) => deadline.id !== id);
    this.tracked = this.tracked.filter((pending) => pending.id !== id);
  }

  #forgetAll() {
    for (const pending of this.tracked) this.#forget(pending.id);
  }

  // Success fades after a few seconds; a failure stays until the next attempt or dismissal.
  #finish(status: CommandStatus) {
    this.status = status;
    clearTimeout(this.#clear);
    this.#clear = setTimeout(() => {
      this.status = "";
    }, 2500);
  }
}
