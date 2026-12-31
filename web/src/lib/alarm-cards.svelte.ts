// The household library, for choosing a card as an alarm sound and naming card alarms in a list.
// Loaded once per settings view from the local library cache; no provider request.
import type { LibraryCard } from "./api/types.gen";
import { SvelteMap } from "svelte/reactivity";
import { getLibrary } from "./library";

export class AlarmCards {
  cards = $state<LibraryCard[]>([]);
  failed = $state(false);
  readonly titles: ReadonlyMap<string, string> = $derived(
    new SvelteMap(this.cards.map((card) => [card.id, card.title])),
  );
  #started = false;

  async load() {
    if (this.#started) return;
    this.#started = true;
    try {
      this.cards = (await getLibrary()).cards;
    } catch {
      this.failed = true;
      this.#started = false;
    }
  }
}
