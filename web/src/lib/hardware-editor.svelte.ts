// One player's hardware settings while an adult edits them: the loaded view, the one open
// draft and the save state. Settings and the player's own Alarms section share it, so both
// keep the same rules: read only on request, one draft at a time, reload after a conflict or
// an uncertain save.
import type { HardwareChange, HardwareView } from "./api/types.gen";
import { hardwareRequest, HardwareError } from "./hardware";
import { m } from "./paraglide/messages.js";

export class HardwareEditor {
  view = $state<HardwareView | null>(null);
  busy = $state(false);
  stale = $state(false);
  saved = $state(false);
  /** The section holding an unsaved draft ("volume", "alarm", "copy", "undo"), or "". */
  draft = $state("");
  error = $state("");
  #player: () => string;
  #controller: AbortController | null = null;
  #active = true;

  /** player returns the current target, or "" when none is chosen or it is no longer visible. */
  constructor(player: () => string) {
    this.#player = player;
  }

  /** True while a section other than this one holds the draft, or while saving or stale. */
  disabled(section: string): boolean {
    return this.busy || this.stale || (this.draft !== "" && this.draft !== section);
  }

  begin(section: string) {
    this.draft = section;
    this.saved = false;
  }
  cancel() {
    this.draft = "";
  }
  hold(busy: boolean) {
    this.busy = busy;
  }
  restored(next: HardwareView) {
    this.busy = false;
    this.view = next;
    this.draft = "";
    this.saved = true;
  }

  /** Drop everything for a player that changed or disappeared. */
  reset() {
    this.#controller?.abort();
    this.view = null;
    this.draft = "";
    this.busy = false;
    this.saved = false;
    this.stale = false;
    this.error = "";
  }

  destroy() {
    this.#active = false;
    this.#controller?.abort();
  }

  async load() {
    const id = this.#player();
    if (!id || this.busy) return;
    const operation = this.#start();
    this.view = null;
    this.draft = "";
    this.stale = false;
    this.saved = false;
    try {
      const next = await hardwareRequest(id, operation.signal);
      if (this.#current(operation, id)) this.view = next;
    } catch {
      if (this.#active && !operation.signal.aborted) this.error = "load";
    } finally {
      this.#finish(operation);
    }
  }

  async change(input: HardwareChange): Promise<boolean> {
    const id = this.#player();
    if (this.busy || this.stale || this.view === null || !id) return false;
    const operation = this.#start();
    try {
      const next = await hardwareRequest(id, operation.signal, input);
      if (!this.#current(operation, id)) return false;
      this.view = next;
      this.draft = "";
      this.saved = true;
      return true;
    } catch (failure) {
      if (this.#active && !operation.signal.aborted) {
        this.error = failure instanceof HardwareError ? failure.kind : "hardware_save_uncertain";
        this.stale = this.error !== "invalid_hardware_settings";
      }
      return false;
    } finally {
      this.#finish(operation);
    }
  }

  #start(): AbortController {
    this.#controller?.abort();
    const operation = new AbortController();
    this.#controller = operation;
    this.busy = true;
    this.error = "";
    this.saved = false;
    return operation;
  }

  #current(operation: AbortController, id: string): boolean {
    return this.#active && !operation.signal.aborted && this.#player() === id;
  }

  #finish(operation: AbortController) {
    if (this.#active && this.#controller === operation) this.busy = false;
  }
}

export function hardwareErrorLabel(value: string): string {
  switch (value) {
    case "load":
      return m.hw_load_failed();
    case "hardware_changed":
      return m.hw_conflict();
    case "invalid_hardware_settings":
      return m.hw_invalid();
    case "hardware_scope_missing":
      return m.hw_scope();
    case "hardware_sign_in_required":
      return m.hw_sign_in();
    default:
      return m.hw_uncertain();
  }
}
