<script lang="ts">
  import { onMount } from "svelte";
  import type {
    AnnotationSummary,
    Annotations,
    CardStreamHealth,
    ContentTitle,
    LibraryCard,
    LibraryView,
    ListenerCard,
  } from "../api/types.gen";
  import type { LibrarySort } from "../library";
  import { nearView } from "../near-view";
  import { m } from "../paraglide/messages.js";
  import LibraryCardGrid from "./LibraryCardGrid.svelte";
  import Button from "./Button.svelte";

  let {
    report,
    matches,
    annotations,
    annotationMap,
    listenerMap,
    matchedTitles,
    streamHealth,
    sort,
    resetKey,
    busy,
    annotationFailed,
    scanned,
    onopen,
    onchanged,
    onreload,
    onbusy,
    onreshuffle,
    onshowall,
  }: {
    report: LibraryView;
    matches: LibraryCard[];
    annotations: Annotations | null;
    annotationMap: ReadonlyMap<string, AnnotationSummary>;
    listenerMap: ReadonlyMap<string, ListenerCard>;
    matchedTitles: ReadonlyMap<string, ContentTitle[]>;
    streamHealth: ReadonlyMap<string, CardStreamHealth>;
    sort: LibrarySort;
    resetKey: string;
    busy: boolean;
    annotationFailed: boolean;
    scanned: boolean;
    onopen: (card: LibraryCard) => void;
    onchanged: (value: Annotations) => void;
    onreload: () => Promise<boolean>;
    onbusy: (value: boolean) => void;
    onreshuffle: () => void;
    onshowall: () => void;
  } = $props();

  let page = $state(1);
  let visible = $derived(matches.slice(0, page * 48));
  // Another 48 cards join while the end of the list is within three screens.
  let sentinel = $state<HTMLElement | null>(null);
  const tilesAhead = nearView(3);

  $effect(() => {
    void visible.length; // watching again after each batch adds another while still in range
    if (!sentinel) return;
    return tilesAhead.watch(sentinel, () => {
      if (page * 48 < matches.length) page++;
    });
  });

  $effect(() => {
    void resetKey;
    page = 1;
  });

  onMount(() => () => tilesAhead.stop());
</script>

{#if !annotations && !annotationFailed}<p class="notice" role="status">
    {m.card_organization_loading()}
  </p>{/if}
{#if sort === "added_at"}<p class="date-help">{m.library_added_help()}</p>
{:else if sort === "changed_at" || sort === "played_at"}<p class="date-help">
    {m.library_date_help()}
  </p>{/if}
{#if sort === "shuffle"}<p class="date-help shuffled">
    {m.library_shuffle_help()}
    <Button
      variant="quiet"
      icon="refresh"
      label={m.library_shuffle_again()}
      onclick={onreshuffle}
    />
  </p>{/if}
{#if scanned}<p class="notice scanned" role="status">
    {m.library_scanned_only({ n: matches.length })}
    <Button variant="quiet" label={m.library_scanned_all()} onclick={onshowall} />
  </p>{/if}
{#if annotations && !busy && matches.length === 0}<p class="notice">
    {report.cards.length === 0 ? m.library_empty() : m.library_no_matches()}
  </p>{/if}
<LibraryCardGrid
  scanCards={report.cards}
  cards={visible}
  {matches}
  annotations={annotationMap}
  listeners={listenerMap}
  {matchedTitles}
  {streamHealth}
  summary={annotations
    ? m.library_count({ shown: String(matches.length), total: String(report.cards.length) })
    : ""}
  shownDate={sort === "added_at" || sort === "changed_at" || sort === "played_at" ? sort : null}
  {resetKey}
  {onopen}
  {onchanged}
  {onreload}
  {onbusy}
/>
{#if visible.length < matches.length}<div
    class="more"
    bind:this={sentinel}
    aria-hidden="true"
  ></div>{/if}

<style>
  .shuffled {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.25rem 0.5rem;
  }
  .date-help {
    font-size: 0.8rem;
    color: var(--text-secondary);
    margin-block: 0.3rem 0.5rem;
  }
  .notice {
    padding-block: 1rem;
  }
  .more {
    height: 1px;
    margin-top: 1.5rem;
  }
</style>
