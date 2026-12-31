<script lang="ts">
  import { onMount } from "svelte";
  import { getHeldCards, getLibrary } from "../library";
  import { returnToLibrary, scanSelection } from "../card-scan/navigation";
  import type { LibraryCard } from "../api/types.gen";
  import { m } from "../paraglide/messages.js";
  import CardPhotoScan from "./CardPhotoScan.svelte";
  let cards = $state<LibraryCard[] | null>(null),
    failed = $state(false),
    complete = $state(false);
  // Embargoed cards are scanned too: the printed card is in the parent's hand.
  // They are recognised and listed, and stay out of the Library until their embargo is lifted.
  let held = $state.raw<ReadonlySet<string>>(new Set());
  const selected = $derived(
    new Set(scanSelection((cards ?? []).filter((card) => !held.has(card.id)))),
  );
  async function load() {
    const library = await getLibrary();
    // Without the embargoed cards the scanner still works on the visible ones.
    complete = library.status === "ready" && library.synced_at > 0;
    const hidden =
        library.quarantine_enabled && library.quarantined.length
          ? await getHeldCards().catch(() => {
              complete = false;
              return [];
            })
          : [],
      known = new Set(library.cards.map((card) => card.id)),
      extra = hidden.filter((card) => !known.has(card.id));
    held = new Set(extra.map((card) => card.id));
    cards = [...library.cards, ...extra];
  }
  onMount(() => {
    load().catch(() => {
      failed = true;
    });
  });
</script>

<main>
  {#if cards}
    <CardPhotoScan
      {cards}
      {complete}
      onphoto={(changed) => {
        cards = (cards ?? []).map((c) => (c.id === changed.id ? changed : c));
      }}
      {held}
      alreadySelected={selected}
      onclose={() => returnToLibrary([...selected])}
      onselect={(ids) => returnToLibrary([...new Set([...selected, ...ids])])}
    />
  {:else if failed}
    <p role="alert">{m.scan_failed()}</p>
    <a href="/library">{m.nav_library()}</a>
  {:else}<p role="status">{m.builder_library_loading()}</p>{/if}
</main>
