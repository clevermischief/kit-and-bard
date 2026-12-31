<script lang="ts">
  // Pick for me in the Library: picks for anyone, one child's profile, or a player (the
  // children linked to it). A pick opens that card's details, where a player is chosen.
  import { onMount } from "svelte";
  import type { LibraryCard, PlayerView } from "../api/types.gen";
  import { activeCards, type PickSource } from "../card-picks";
  import { getPlayers } from "../players";
  import { m } from "../paraglide/messages.js";
  import CardPicks from "./CardPicks.svelte";
  import PicksFor from "./PicksFor.svelte";
  import Sheet from "./Sheet.svelte";

  let {
    source,
    onopen,
    onclose,
  }: { source: PickSource; onopen: (card: LibraryCard) => void; onclose: () => void } = $props();
  let who = $state<number[]>([]);
  let players = $state<PlayerView[]>([]);
  let pool = $derived(activeCards(source));
  onMount(() => {
    getPlayers()
      .then((fleet) => {
        if (fleet.status === "ready") players = fleet.players;
      })
      .catch(() => {
        /* Profiles alone still work. */
      });
  });
</script>

<Sheet title={m.picks_title()} {onclose}>
  <PicksFor
    listeners={source.listeners?.listeners ?? []}
    {players}
    onwho={(value) => (who = value)}
  />
  <CardPicks
    {pool}
    favourites={source}
    {who}
    cover={(card) => card.cover_url}
    label={(card) => m.picks_open({ title: card.title })}
    onpick={onopen}
  />
</Sheet>
