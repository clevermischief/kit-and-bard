<script lang="ts">
  import { onMount } from "svelte";
  import type { PlayerPreference } from "../api/types.gen";
  import { getPlayerPreferences } from "../player-preferences";
  import { pathForPlayer } from "../navigation";
  import { m } from "../paraglide/messages.js";

  // Each player's volume limits and alarms moved to its own page. Settings > Players keeps
  // the way in: one link per player, hidden players included, until one page for every player's
  // settings arrives.
  let { available }: { available: boolean } = $props();
  let rows = $state<PlayerPreference[]>([]);
  let failed = $state(false);
  onMount(() => {
    if (!available) return;
    getPlayerPreferences()
      .then((prefs) => {
        rows = prefs.players;
      })
      .catch(() => {
        failed = true;
      });
  });
</script>

<section
  class="rounded-xl border border-border bg-surface px-4 py-3"
  aria-labelledby="settings-links-heading"
>
  <h3 id="settings-links-heading" class="text-sm font-semibold">{m.hw_heading()}</h3>
  {#if !available}<p class="mt-2 text-sm text-muted">{m.settings_connect_players()}</p>
  {:else}
    <p class="mt-2 text-sm text-muted">{m.player_page_settings_moved()}</p>
    {#if failed}<p role="alert" class="mt-2">{m.player_preferences_failed()}</p>{/if}
    <ul class="mt-2 grid gap-1">
      {#each rows as row (row.id)}
        <li>
          <a class="link" href={`${pathForPlayer(row.id)}?section=settings`}>
            {row.alias || row.name || m.player_unnamed()}
          </a>
        </li>
      {/each}
    </ul>
  {/if}
</section>

<style>
  .link {
    display: inline-flex;
    align-items: center;
    min-height: var(--hit-target);
    color: var(--accent-kit);
    font-weight: 600;
    text-decoration: underline;
    text-underline-offset: 0.2em;
  }
</style>
