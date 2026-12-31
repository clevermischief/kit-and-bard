<script lang="ts">
  import { go } from "../navigation";
  import { untrack } from "svelte";
  import type { PlayerView } from "../api/types.gen";
  import { getPlayerPreferences } from "../player-preferences";
  import { m } from "../paraglide/messages.js";
  import Button from "./Button.svelte";
  import EmptyState from "./EmptyState.svelte";
  import PlayerPageLive from "./PlayerPageLive.svelte";
  import PlayerPageSettings from "./PlayerPageSettings.svelte";
  import Notice from "./Notice.svelte";

  // One player's own page, opened from its tile at /players/<id>. The Players page holds
  // the live data and passes this player in, so both show the same reports. A hidden player
  // is not in that list: its page says so, leads to Manage players and keeps the player's
  // own settings, without anything it played.
  let {
    id,
    player,
    players,
    ready,
    loading,
    readOnly = false,
    routineChanges = 0,
    onback,
  }: {
    id: string;
    player: PlayerView | null;
    players: PlayerView[];
    ready: boolean;
    loading: boolean;
    readOnly?: boolean;
    routineChanges?: number;
    onback: () => void;
  } = $props();

  // "" while unknown; the hidden player's name once Manage players says it is hidden.
  let hidden = $state("");
  let looking = $state(false);
  let checked = "";
  $effect(() => {
    if (player || !ready || checked === id) return;
    const wanted = id;
    checked = wanted;
    untrack(() => {
      hidden = "";
      looking = true;
    });
    void getPlayerPreferences()
      .then((prefs) => {
        const row = prefs.players.find((p) => p.id === wanted);
        if (row?.hidden && checked === wanted) hidden = row.alias || row.name || m.player_unnamed();
      })
      .catch(() => {
        /* treated as not found; Back still works */
      })
      .finally(() => {
        if (checked === wanted) looking = false;
      });
  });
</script>

<div class="player-page-wrap">
  <div class="back">
    <Button variant="quiet" icon="previous" label={m.player_page_back()} onclick={onback} />
  </div>
  {#if player}<PlayerPageLive {player} {players} {readOnly} {routineChanges} />
  {:else if loading || looking}<p role="status" class="text-muted">{m.players_loading()}</p>
  {:else if !ready}
    <EmptyState art="unavailable" title={m.players_unreachable_title()}>
      {m.player_page_unavailable()}
    </EmptyState>
  {:else if hidden}
    <h2 class="hidden-name">{hidden}</h2>
    <Notice>{m.player_page_hidden()}</Notice>
    <div class="manage">
      <Button
        label={m.player_preferences_heading()}
        onclick={() => {
          go("/settings/players");
        }}
      />
    </div>
    <div class="panel"><PlayerPageSettings {id} {players} /></div>
  {:else}
    <EmptyState title={m.player_page_missing_title()}>{m.player_page_missing()}</EmptyState>
  {/if}
</div>

<style>
  .player-page-wrap {
    display: grid;
    gap: 0.75rem;
  }
  .back {
    justify-self: start;
    margin-inline-start: -0.5rem;
  }
  .hidden-name {
    font-family: var(--font-heading);
    font-size: 1.9rem;
    font-weight: 700;
    letter-spacing: -0.03em;
    overflow-wrap: anywhere;
  }
  .manage {
    justify-self: start;
  }
  .panel {
    padding: 1.1rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-lg);
    background: var(--bg-surface);
    box-shadow: var(--shadow-raised);
  }
  @media (max-width: 639px) {
    .hidden-name {
      font-size: 1.5rem;
    }
    .panel {
      padding: 0.9rem;
      border-radius: var(--radius-md);
    }
  }
</style>
