<script lang="ts">
  import { PreferenceDraft } from "../preference-draft.svelte";
  import { onMount } from "svelte";
  import { m } from "../paraglide/messages.js";
  import PlayerPreferenceFields from "./PlayerPreferenceFields.svelte";

  // This player's local name, shell colour and History pause, on its page. The household
  // list is saved whole, under its revision, so another tab's change is a conflict, never lost.
  // Order and hiding are household choices and stay in Settings > Manage players.
  let { id }: { id: string } = $props();
  const form = new PreferenceDraft();
  let row = $derived(form.draft?.players.find((p) => p.id === id));
  onMount(() => {
    void form.load();
  });
</script>

<section class="prefs" aria-labelledby="player-prefs-heading">
  <h4 id="player-prefs-heading">{m.player_page_preferences()}</h4>
  {#if form.error}<p role="alert">
      {form.error === "conflict" ? m.player_preferences_conflict() : m.player_preferences_failed()}
    </p>{/if}
  {#if form.busy}<p role="status" class="text-sm text-muted">
      {m.player_preferences_working()}
    </p>{/if}
  {#if form.saved}<p role="status">{m.player_preferences_saved()}</p>{/if}
  {#if row}
    {@const player = row}
    <form onsubmit={(event) => void form.save(event)} class="grid gap-3">
      <fieldset disabled={form.busy} class="grid min-w-0 gap-3">
        <legend class="sr-only">{m.player_page_preferences()}</legend>
        <PlayerPreferenceFields {player} onchange={(patch) => form.change(player, patch)} />
      </fieldset>
      <div class="flex flex-wrap gap-2">
        <button
          type="submit"
          class="min-h-11 rounded border border-border bg-surface-raised px-4"
          disabled={form.busy}
        >
          {m.player_preferences_save()}
        </button>
        <button
          type="button"
          class="min-h-11 rounded border border-border px-4"
          onclick={() => void form.load()}
          disabled={form.busy}
        >
          {m.player_preferences_reload()}
        </button>
      </div>
    </form>
  {:else if !form.busy && form.error}<button type="button" onclick={() => void form.load()}>
      {m.player_preferences_reload()}
    </button>
  {/if}
</section>

<style>
  .prefs {
    display: grid;
    gap: 0.75rem;
    padding-top: 1rem;
    border-top: 1px solid var(--border-subtle);
  }
  h4 {
    font-weight: 650;
  }
</style>
