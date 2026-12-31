<script lang="ts">
  import type { PlayerView } from "../api/types.gen";
  import SessionProgress from "./SessionProgress.svelte";
  import TrackProgress from "./TrackProgress.svelte";

  // A connected stream can have both a chapter and a whole-title clock. A player's own
  // track clock is the fallback when the service has no positions to show.
  let { player, playing }: { player: PlayerView; playing: boolean } = $props();
</script>

{#if player.session && (player.session.part_position !== null || player.session.item_position !== null)}
  <SessionProgress session={player.session} />
{:else if player.position !== null && player.duration !== null && player.duration > 0}
  <TrackProgress
    position={player.position}
    duration={player.duration}
    observedAt={player.position_observed_at ?? 0}
    {playing}
  />
{/if}
