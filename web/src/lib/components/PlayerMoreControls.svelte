<script lang="ts">
  import type { PlayerView } from "../api/types.gen";
  import type { PlayerCommander } from "../player-commander.svelte";
  import { m } from "../paraglide/messages.js";
  import ControlButton from "./ControlButton.svelte";
  import PlayerSeekForm from "./PlayerSeekForm.svelte";
  import PlayerNightLight from "./PlayerNightLight.svelte";

  // The controls a parent needs now and then, below the everyday ones on the player's page.
  // Feedback shows with the everyday controls.
  let { player, commander }: { player: PlayerView; commander: PlayerCommander } = $props();
  let online = $derived(player.connection === "online");
</script>

{#if online || player.can_refresh}
  <section class="more" aria-labelledby="player-more-heading">
    <h3 id="player-more-heading">{m.player_page_more_controls()}</h3>
    <div class="row">
      {#if online}<ControlButton
          label={m.controls_stop()}
          icon="stop"
          text={m.controls_stop()}
          disabled={!commander.enabled("stop")}
          pending={commander.isPending("stop")}
          onactivate={() => void commander.send("stop")}
        />{/if}
      {#if player.can_refresh}<ControlButton
          label={m.controls_refresh()}
          icon="refresh"
          text={m.controls_refresh()}
          disabled={commander.locked}
          pending={commander.isPending("refresh")}
          onactivate={() => void commander.send("refresh")}
        />{/if}
    </div>
    {#if online && player.active_card_id}<PlayerSeekForm {player} {commander} />{/if}
    {#if online}<PlayerNightLight {player} {commander} />{/if}
  </section>
{/if}

<style>
  .more {
    display: grid;
    gap: 1.25rem;
  }
  .more > :global(fieldset),
  .more > :global(form) {
    padding-top: 1rem;
    border-top: 1px solid var(--border-subtle);
  }
  h3 {
    font-weight: 650;
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
  }
</style>
