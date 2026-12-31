<script lang="ts">
  // Stream badges in the Library use the server's latest results. A card's streams are
  // checked when its details open; the Library itself shows no summary.
  import { onMount } from "svelte";
  import type { CardStreamHealth } from "../api/types.gen";
  import { getLibraryStreams } from "../streams";

  let { onhealth }: { onhealth: (health: ReadonlyMap<string, CardStreamHealth>) => void } =
    $props();
  onMount(() => {
    getLibraryStreams()
      .then((next) => onhealth(new Map(next.map((card) => [card.card_id, card]))))
      .catch(() => {
        /* No badges until a check works. */
      });
  });
</script>
