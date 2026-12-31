<script lang="ts">
  import { onMount } from "svelte";
  import { PreferenceDraft } from "../preference-draft.svelte";
  import { movePreference } from "../player-preferences";
  import { m } from "../paraglide/messages.js";
  import PlayerPreferenceFields from "./PlayerPreferenceFields.svelte";
  import { pathForPlayer } from "../navigation";
  let { available = true, expanded = false }: { available?: boolean; expanded?: boolean } =
    $props();

  let open = $state(false);
  // A Settings page that holds only a few panels opens them; the toggle then loads them.
  onMount(() => {
    if (expanded) open = true;
  });
  const form = new PreferenceDraft();
  function move(index: number, direction: number) {
    if (form.draft) form.draft.players = movePreference(form.draft.players, index, direction);
    form.saved = false;
  }
</script>

<details
  bind:open
  ontoggle={(event) => {
    if (available && event.currentTarget.open && !form.draft && !form.busy) void form.load();
  }}
  class="rounded-xl border border-border bg-surface px-4"
>
  <summary class="min-h-11 cursor-pointer py-3 text-sm font-semibold">
    {m.player_preferences_heading()}
  </summary>
  {#if open && !available}<p class="mb-4 text-sm text-muted">{m.settings_connect_players()}</p>
  {:else if open}
    <div class="mb-4 mt-3 grid gap-3">
      <p class="text-sm text-muted">{m.player_preferences_help()}</p>
      {#if form.error}<p role="alert">
          {form.error === "conflict"
            ? m.player_preferences_conflict()
            : m.player_preferences_failed()}
        </p>{/if}
      {#if form.busy}<p role="status">{m.player_preferences_working()}</p>{/if}
      {#if form.saved}<p role="status">{m.player_preferences_saved()}</p>{/if}
      {#if form.draft}
        <form onsubmit={(event) => void form.save(event)} class="grid gap-3">
          <fieldset disabled={form.busy} class="grid min-w-0 gap-3">
            <legend class="sr-only">{m.player_preferences_heading()}</legend>
            {#each form.draft.players as player, index (player.id)}
              <fieldset class="grid min-w-0 gap-3 rounded-lg border border-border p-3">
                <legend class="break-words px-1 font-semibold">
                  {player.name || m.player_unnamed()}
                </legend>
                <!-- Everything else about it, hidden or not, is on its page. -->
                <a
                  class="inline-flex min-h-11 items-center justify-self-start text-sm font-semibold text-kit underline underline-offset-4"
                  href={pathForPlayer(player.id)}
                  aria-label={m.player_page_open({
                    name: player.alias || player.name || m.player_unnamed(),
                  })}
                >
                  {m.player_page_link()}
                </a>
                <PlayerPreferenceFields {player} onchange={(patch) => form.change(player, patch)} />
                <label class="flex min-h-11 items-center gap-2">
                  <input
                    type="checkbox"
                    bind:checked={player.hidden}
                    onchange={() => (form.saved = false)}
                  />
                  {m.player_preferences_hidden()}
                </label>
                <div class="flex flex-wrap gap-2">
                  <button
                    type="button"
                    class="min-h-11 rounded border border-border px-3"
                    disabled={index === 0}
                    onclick={() => move(index, -1)}
                    aria-label={m.player_preferences_up_label({
                      name: player.alias || player.name || m.player_unnamed(),
                    })}
                  >
                    {m.player_preferences_up()}
                  </button>
                  <button
                    type="button"
                    class="min-h-11 rounded border border-border px-3"
                    disabled={index === form.draft.players.length - 1}
                    onclick={() => move(index, 1)}
                    aria-label={m.player_preferences_down_label({
                      name: player.alias || player.name || m.player_unnamed(),
                    })}
                  >
                    {m.player_preferences_down()}
                  </button>
                </div>
              </fieldset>
            {/each}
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
      {:else if !form.busy}
        <button class="min-h-11 rounded border border-border px-4" onclick={() => void form.load()}>
          {m.player_preferences_reload()}
        </button>
      {/if}
    </div>
  {/if}
</details>
