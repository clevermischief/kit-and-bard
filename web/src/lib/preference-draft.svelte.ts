import type { PlayerPreference, PlayerPreferences } from "./api/types.gen";
import {
  getPlayerPreferences,
  putPlayerPreferences,
  PreferencesConflict,
} from "./player-preferences";

export class PreferenceDraft {
  draft = $state<PlayerPreferences | null>(null);
  busy = $state(false);
  saved = $state(false);
  error = $state("");

  change(player: PlayerPreference, patch: Partial<PlayerPreference>) {
    Object.assign(player, patch);
    this.saved = false;
  }

  async load() {
    if (this.busy) return;
    this.busy = true;
    this.error = "";
    this.saved = false;
    try {
      this.draft = await getPlayerPreferences();
    } catch {
      this.error = "load";
    } finally {
      this.busy = false;
    }
  }

  async save(event: SubmitEvent) {
    event.preventDefault();
    if (!this.draft || this.busy) return;
    this.busy = true;
    this.error = "";
    this.saved = false;
    try {
      this.draft = await putPlayerPreferences(this.draft);
      this.saved = true;
    } catch (failure) {
      this.error = failure instanceof PreferencesConflict ? "conflict" : "save";
    } finally {
      this.busy = false;
    }
  }
}
