<script lang="ts">
  import { onMount, tick } from "svelte";
  import { addressParam, go, here, withParam } from "../navigation";
  import type {
    Annotation,
    Annotations,
    CardStreamHealth,
    ContentIndex,
    LibraryCard,
    LibraryView,
    ListenerOverview,
  } from "../api/types.gen";
  import { scanSelection } from "../card-scan/navigation";
  import { getLibrary, type LibrarySort } from "../library";
  import { getContents } from "../library-contents";
  import { getAnnotations } from "../card-annotations";
  import { cardIndex, getListeners, withCard } from "../listeners";
  import type { LibraryShow } from "../library-views";
  import { m } from "../paraglide/messages.js";
  import { newSeed } from "../shuffle";
  import { loadLibraryPrefs, saveLibraryPrefs } from "../library-prefs";
  import LibraryQuarantine from "./LibraryQuarantine.svelte";
  import LibraryStatusBanners from "./LibraryStatusBanners.svelte";
  import LibraryToolbar from "./LibraryToolbar.svelte";
  import LibraryActiveList from "./LibraryActiveList.svelte";
  import LibraryOverlays from "./LibraryOverlays.svelte";
  import PageHeader from "./PageHeader.svelte";
  import Button from "./Button.svelte";
  import Notice from "./Notice.svelte";
  import EmptyState from "./EmptyState.svelte";
  import {
    filterLibraryCards,
    LatestRequest,
    libraryViewChanged,
    mergeAnnotation,
    mergeAnnotationSummaries,
    replaceLibraryCard,
  } from "./library-dashboard";

  let report = $state<LibraryView | null>(null);
  let busy = $state(false);
  let failed = $state(false);
  let query = $state("");
  // The last view used in this browser; a shuffle gets a new seed on every visit.
  const remembered = loadLibraryPrefs(globalThis.localStorage);
  let kind = $state(remembered.kind);
  let sort = $state<LibrarySort>(remembered.sort);
  let ascending = $state(remembered.ascending);
  const reviewEmbargo = addressParam(here(), "view") === "embargo";
  let collection = $state<LibraryShow | "quarantined">(
    reviewEmbargo ? "quarantined" : remembered.collection,
  );
  let minStars = $state(remembered.minStars);
  let seed = $state(newSeed());
  // A gift review only opens by explicit choice on this visit.
  $effect(() => {
    if (collection !== "quarantined")
      saveLibraryPrefs(globalThis.localStorage, { kind, sort, ascending, collection, minStars });
  });

  let listeners = $state<ListenerOverview | null>(null);
  let listenersFailed = $state(false);
  let listenerMap = $derived(cardIndex(listeners));
  let annotations = $state<Annotations | null>(null);
  let streamHealth = $state<ReadonlyMap<string, CardStreamHealth>>(new Map());
  let annotationFailed = $state(false);
  let bulkBusy = $state(false);
  let annotationMap = $derived(
    new Map(annotations?.cards.map((item) => [item.card_id, item]) ?? []),
  );
  // Phones show the search box and fold the other filters behind one button.
  let filtersOpen = $state(false);
  let selectedCard = $state<LibraryCard | null>(null);
  let picksOpen = $state(false);
  let inspectorOpener: HTMLElement | null = null;
  let contents = $state<ContentIndex | null>(null);
  let indexFailed = $state(false);
  // Back from a card scan, the Library shows only the scanned cards, all selected, until the parent asks for all.
  let scanned = $state<ReadonlySet<string> | null>(null);
  const indexRequest = new LatestRequest();
  const annotationRequest = new LatestRequest();

  let filtered = $derived(
    filterLibraryCards({
      cards: report?.cards ?? [],
      titles: contents?.titles ?? [],
      query,
      hasAnnotations: annotations !== null,
      annotationMap,
      listenerMap,
      streamHealth,
      collection,
      kind,
      minStars,
      sort,
      ascending,
      seed,
      scanned,
    }),
  );
  let resetKey = $derived(
    [query, kind, sort, String(ascending), collection, String(minStars), String(seed)].join("\0"),
  );

  // A remembered child's favourites view falls back once that child is gone.
  $effect(() => {
    if (
      listeners &&
      collection.startsWith("listener:") &&
      !listeners.listeners.some((item) => `listener:${item.id}` === collection)
    )
      collection = "library";
  });

  async function load(sync = false) {
    if (busy) return;
    busy = true;
    failed = false;
    try {
      report = await getLibrary(sync);
      if (scanned === null && report.status === "ready") {
        const ids = scanSelection(report.cards);
        if (ids.length) scanned = new Set(ids);
      }
      // On entry, check at most hourly; searching/sorting never calls Yoto.
      if (!sync && report.status === "ready" && Date.now() - report.synced_at >= 3600000)
        report = await getLibrary(true);
      if (report.status === "ready") {
        void loadContents();
        void loadAnnotations();
        void loadListeners();
      }
    } catch {
      failed = true;
    } finally {
      busy = false;
    }
  }

  async function loadContents() {
    const result = await indexRequest.run(getContents);
    if (result.status === "ok") {
      contents = result.value;
      indexFailed = false;
    } else if (result.status === "error") {
      indexFailed = true;
    }
  }

  async function loadAnnotations() {
    const result = await annotationRequest.run(getAnnotations);
    if (result.status === "ok") {
      annotations = result.value;
      annotationFailed = false;
      return true;
    }
    if (result.status === "error") annotationFailed = true;
    return false;
  }

  // Listener favourites and ratings only add views; the Library works without them.
  async function loadListeners() {
    try {
      listeners = await getListeners();
      listenersFailed = false;
    } catch {
      listenersFailed = true;
    }
  }

  function organized(value: Annotation) {
    annotations = mergeAnnotation(annotations, value);
  }

  function openInspector(card: LibraryCard) {
    inspectorOpener = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    selectedCard = card;
  }

  async function closeInspector() {
    selectedCard = null;
    await tick();
    if (inspectorOpener?.isConnected) inspectorOpener.focus();
    else document.querySelector<HTMLInputElement>(".search input")?.focus();
    inspectorOpener = null;
  }

  function applyLibraryView(latest: LibraryView) {
    report = latest;
    if (selectedCard && !latest.cards.some((card) => card.id === selectedCard?.id))
      void closeInspector();
    if (latest.status === "ready") {
      void loadContents();
      void loadAnnotations();
    }
  }

  async function refreshLibraryView() {
    const previous = report;
    try {
      const latest = await getLibrary();
      if (busy || bulkBusy || report !== previous) return;
      if (libraryViewChanged(previous, latest)) applyLibraryView(latest);
    } catch {
      /* Keep the last successful snapshot. */
    }
  }

  onMount(() => {
    if (reviewEmbargo) history.replaceState(history.state, "", withParam(here(), "view", ""));
    void load();
    const timer = setInterval(() => {
      if (
        report?.status === "ready" &&
        (indexFailed || !contents || contents.indexed_cards < contents.total_cards)
      )
        void loadContents();
    }, 30000);
    const refresh = setInterval(() => {
      if (!busy && !bulkBusy && report?.status === "ready") void refreshLibraryView();
    }, 6000);
    return () => {
      clearInterval(timer);
      clearInterval(refresh);
      indexRequest.abort();
      annotationRequest.abort();
    };
  });
</script>

<section aria-labelledby="library-heading">
  <PageHeader id="library-heading" title={m.nav_library()} intro={m.library_intro()}>
    {#snippet actions()}
      <div class="header-actions">
        {#if report?.status === "ready"}<Button
            variant="primary"
            icon="studio"
            label={m.picks_title()}
            disabled={bulkBusy || !annotations}
            onclick={() => (picksOpen = true)}
          />{/if}
        <Button
          icon="refresh"
          iconOnly
          label={busy ? m.library_syncing() : m.library_sync()}
          pending={busy}
          disabled={bulkBusy || report?.status !== "ready"}
          onclick={() => void load(true)}
        />
      </div>
    {/snippet}
  </PageHeader>
  {#if failed}<Notice tone="error">
      {m.library_sync_failed()}
      <Button variant="quiet" label={m.library_retry()} onclick={() => void load()} />
    </Notice>{/if}
  {#if busy && !report}<p role="status" class="notice">{m.library_syncing()}</p>{/if}
  {#if report?.status === "ready"}
    <LibraryStatusBanners
      additions={report.additions ?? []}
      quarantined={collection === "quarantined"}
      {contents}
      {indexFailed}
      {listenersFailed}
      {annotationFailed}
      onhealth={(value) => (streamHealth = value)}
      onretrylisteners={() => void loadListeners()}
      onretryannotations={() => void loadAnnotations()}
    />
    <LibraryToolbar
      bind:query
      bind:collection
      bind:kind
      bind:minStars
      bind:sort
      bind:ascending
      bind:filtersOpen
      {listeners}
      quarantinedCount={report.quarantined?.length ?? 0}
      syncedAt={report.synced_at}
      {bulkBusy}
      onshuffle={() => (seed = newSeed())}
    />
    {#if collection === "quarantined"}
      <LibraryQuarantine
        {report}
        disabled={busy}
        onbusy={(value) => (bulkBusy = value)}
        onrefresh={applyLibraryView}
      />
    {:else}
      <LibraryActiveList
        {report}
        matches={filtered.matches}
        {annotations}
        {annotationMap}
        {listenerMap}
        matchedTitles={filtered.matchedTitles}
        {streamHealth}
        {sort}
        {resetKey}
        {busy}
        {annotationFailed}
        scanned={scanned !== null}
        onopen={openInspector}
        onchanged={(value) => (annotations = mergeAnnotationSummaries(annotations, value))}
        onreload={loadAnnotations}
        onbusy={(value) => (bulkBusy = value)}
        onreshuffle={() => (seed = newSeed())}
        onshowall={() => (scanned = null)}
      />
    {/if}
  {:else if report}
    <EmptyState title={m.library_connect_title()}>
      {m.library_connect()}
      {#snippet actions()}<Button
          variant="primary"
          icon="link"
          label={m.library_connect_action()}
          onclick={() => {
            go("/settings");
          }}
        />{/snippet}
    </EmptyState>
  {/if}
</section>
<LibraryOverlays
  {report}
  {annotations}
  {annotationMap}
  {listeners}
  {bulkBusy}
  {picksOpen}
  {selectedCard}
  onclosepicks={() => (picksOpen = false)}
  onopen={openInspector}
  oncloseinspector={() => void closeInspector()}
  onphoto={(next) => (report = replaceLibraryCard(report, next))}
  onorganized={organized}
  onfavourites={(value) => {
    if (listeners) listeners = withCard(listeners, value);
  }}
  onbusy={(value) => (bulkBusy = value)}
  onrefresh={(value, id) => {
    applyLibraryView(value);
    if (!value.cards.some((card) => card.id === id) && selectedCard) void closeInspector();
  }}
/>

<style>
  .header-actions {
    display: flex;
    gap: 0.5rem;
    align-items: center;
  }
  .header-actions :global(.kb-button) {
    white-space: nowrap;
  }
  .notice {
    padding-block: 1rem;
  }
  section :global(.notice + *) {
    margin-top: 0;
  }
</style>
