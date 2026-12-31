<script lang="ts">
  import type { LibraryCard } from "../api/types.gen";
  import { digitalCoverURL } from "../artwork";
  import { m } from "../paraglide/messages.js";

  let { card }: { card: LibraryCard } = $props();
  const digital = $derived(digitalCoverURL(card));
</script>

{#if card.photo_url}<img
    src={card.photo_url}
    alt={m.photo_front()}
    title={m.photo_front()}
    loading="lazy"
  />{/if}
{#if digital}<img
    src={digital}
    alt={m.scan_cover_alt({ title: card.title })}
    title={m.scan_cover_alt({ title: card.title })}
    loading="lazy"
  />{/if}

<style>
  img {
    display: block;
    width: 100%;
    min-width: 0;
    aspect-ratio: 54/85;
    object-fit: contain;
    border-radius: var(--radius-sm);
    background: var(--bg-surface);
  }
</style>
