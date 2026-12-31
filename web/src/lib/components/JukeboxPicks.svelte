<script lang="ts">
  // Pick for me on the jukebox: the Library's picks for the child chosen on the
  // page, else for the children linked to the chosen player. The covers fill the dialog, as
  // many as fit, so nothing scrolls. A pick plays on the chosen player at once. The cards and
  // children are taken as they were when it opened: a player report every few seconds must
  // not draw new picks; only New picks does.
  import { untrack } from "svelte";
  import type { HeraldCard } from "../api/types.gen";
  import { jukeboxFavourites, picksGrid } from "../jukebox-browse";
  import { m } from "../paraglide/messages.js";
  import CardPicks from "./CardPicks.svelte";
  import JukeboxDialog from "./JukeboxDialog.svelte";

  let {
    cards,
    who,
    enabled,
    busy,
    onplay,
    onclose,
  }: {
    cards: HeraldCard[];
    who: number[];
    enabled: boolean;
    busy: string;
    onplay: (card: HeraldCard) => void;
    onclose: () => void;
  } = $props();
  const pool = untrack(() => cards);
  const listeners = untrack(() => who);
  const favourites = jukeboxFavourites(pool);
  let width = $state(0),
    height = $state(0);
  // The hint and the big New picks take about 9.5rem of the box. Rounded to whole pixels, so
  // a sub-pixel jitter in the box size never deals again.
  let grid = $derived(
    width > 0 && height > 0
      ? picksGrid(Math.round(width), Math.max(120, Math.round(height) - 152))
      : undefined,
  );
  let dialog: ReturnType<typeof JukeboxDialog> | undefined = $state();
</script>

<JukeboxDialog bind:this={dialog} title={m.picks_title()} wide {onclose}>
  <div class="fit" bind:clientWidth={width} bind:clientHeight={height}>
    {#if grid}
      <CardPicks
        {pool}
        {favourites}
        who={listeners}
        {grid}
        cover={(card) => card.cover}
        label={(card) => m.jukebox_page_play_card({ title: card.title })}
        disabled={!enabled || busy !== ""}
        pending={busy.startsWith("card-") ? busy.slice(5) : ""}
        onpick={(card) => {
          onplay(card);
          dialog?.close();
        }}
      />
    {/if}
  </div>
</JukeboxDialog>

<style>
  .fit {
    display: flex;
    flex-direction: column;
    height: 100%;
    min-height: 0;
  }
  .fit :global(ul) {
    flex: 1 1 0;
  }
  /* New picks is a big target for small hands. */
  .fit :global(.again button) {
    min-height: 4rem;
    padding-inline: 2.25rem;
    font-size: 1.25rem;
    border-radius: 999px;
  }
  .fit :global(.again svg) {
    width: 1.6rem;
    height: 1.6rem;
  }
</style>
