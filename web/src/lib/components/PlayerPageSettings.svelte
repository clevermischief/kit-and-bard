<script lang="ts">
  import { onMount, tick } from "svelte";
  import type { PlayerView } from "../api/types.gen";
  import { addressParam, here } from "../navigation";
  import { m } from "../paraglide/messages.js";
  import PlayerLimitsAlarms from "./PlayerLimitsAlarms.svelte";
  import PlayerPreferenceEditor from "./PlayerPreferenceEditor.svelte";

  // The settings that belong to this one player, on its page: volume limits and alarms,
  // then its name, colour and History pause. "/players/<id>?section=settings" (from Settings >
  // Players) opens the limits and scrolls here.
  let { id, players }: { id: string; players: PlayerView[] } = $props();
  const linked = addressParam(here(), "section") === "settings";
  let section: HTMLElement | undefined = $state();
  onMount(() => {
    if (linked)
      void tick().then(() =>
        requestAnimationFrame(() => section?.scrollIntoView({ block: "start" })),
      );
  });
</script>

<section class="settings" bind:this={section} aria-labelledby="player-settings-heading">
  <h3 id="player-settings-heading">{m.player_page_settings()}</h3>
  <PlayerLimitsAlarms {id} {players} startOpen={linked} />
  {#key id}<PlayerPreferenceEditor {id} />{/key}
</section>

<style>
  .settings {
    display: grid;
    gap: 1rem;
    scroll-margin-top: 6rem;
  }
  h3 {
    font-weight: 650;
  }
</style>
