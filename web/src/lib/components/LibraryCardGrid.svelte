<script lang="ts">
  import { onMount } from "svelte";
  import type {
    AnnotationSummary,
    Annotations,
    CardStreamHealth,
    ContentTitle,
    LibraryCard,
    ListenerCard,
  } from "../api/types.gen";
  import { saveVisibility } from "../card-annotations";
  import { isFavourite } from "../library-views";
  import { selectionRange, toggleSelection } from "../library-selection";
  import { selectionGestures } from "../library-selection-gestures";
  import { m } from "../paraglide/messages.js";
  import { nearView } from "../near-view";
  import { openSweep, scanSelection } from "../card-scan/navigation";
  import { untrack } from "svelte";
  import LibraryCardTile from "./LibraryCardTile.svelte";
  let {
    scanCards,
    cards,
    matches,
    annotations,
    listeners = new Map(),
    matchedTitles,
    streamHealth = new Map(),
    summary = "",
    shownDate = null,
    resetKey,
    onopen,
    onchanged,
    onreload,
    onbusy,
  }: {
    scanCards: LibraryCard[];
    cards: LibraryCard[];
    matches: LibraryCard[];
    annotations: ReadonlyMap<string, AnnotationSummary>;
    listeners?: ReadonlyMap<string, ListenerCard>;
    streamHealth?: ReadonlyMap<string, CardStreamHealth>;
    matchedTitles: ReadonlyMap<string, ContentTitle[]>;
    summary?: string;
    shownDate?: "added_at" | "changed_at" | "played_at" | null;
    resetKey: string;
    onopen: (card: LibraryCard) => void;
    onchanged: (value: Annotations) => void;
    onreload: () => Promise<boolean>;
    onbusy: (busy: boolean) => void;
  } = $props();
  let grid: HTMLDivElement;
  let selecting = $state(false),
    busy = $state(false),
    error = $state(""),
    confirmed = $state(false);
  let selected = $state(new Set<string>()),
    anchor = "",
    dragAnchor = "",
    dragBase = new Set<string>();
  let controller: AbortController | null = null;
  const coversAhead = nearView(2); // covers load within two screens of view
  const ids = $derived(matches.map((card) => card.id));
  $effect(() => {
    void resetKey;
    untrack(() => {
      const ids = scanSelection(scanCards);
      if (history.state?.scanSelection) {
        const state = { ...history.state };
        delete state.scanSelection;
        history.replaceState(state, "");
      }
      selected = new Set(ids);
      if (ids.length) selecting = true;
    });
    anchor = "";
  });
  function pick(id: string, range = false) {
    if (busy) return;
    selecting = true;
    confirmed = false;
    selected =
      range && anchor ? selectionRange(ids, anchor, id, selected) : toggleSelection(selected, id);
    if (!range || !anchor) anchor = id;
  }
  function activate(event: MouseEvent, card: LibraryCard) {
    if (selecting || event.ctrlKey || event.metaKey || event.shiftKey) {
      event.preventDefault();
      pick(card.id, event.shiftKey);
    } else onopen(card);
  }
  function startDrag(id: string): boolean {
    if (busy) return false;
    selecting = true;
    confirmed = false;
    dragAnchor = anchor = id;
    dragBase = new Set(selected);
    selected = selectionRange(ids, id, id, dragBase);
    return true;
  }
  async function apply(visibility: string) {
    if (busy || error || !selected.size) return;
    const changes = [...selected].map((id) => ({
      card_id: id,
      revision: annotations.get(id)?.revision ?? 0,
    }));
    const current = new AbortController();
    controller = current;
    const deadline = setTimeout(() => current.abort(), 10000);
    busy = true;
    onbusy(true);
    confirmed = false;
    try {
      const result = await saveVisibility(visibility, changes, current.signal);
      if (controller !== current) return;
      onchanged(result);
      selected = new Set();
      anchor = "";
      confirmed = true;
    } catch (cause: unknown) {
      if (controller === current)
        error = cause instanceof Error && cause.message === "conflict" ? "conflict" : "failed";
    } finally {
      clearTimeout(deadline);
      if (controller === current) {
        busy = false;
        onbusy(false);
      }
    }
  }
  async function reload() {
    if (await onreload()) error = "";
  }
  onMount(() => {
    const stop = selectionGestures(grid, {
      start: startDrag,
      drag: (id) => {
        if (!busy) selected = selectionRange(ids, dragAnchor, id, dragBase);
      },
    });
    return () => {
      stop();
      coversAhead.stop();
      controller?.abort();
      controller = null;
      onbusy(false);
    };
  });
</script>

<div class="selection-toolbar" aria-label={m.library_select()}>
  <p class="count" role="status">{summary}</p>
  <button
    disabled={busy || (matches.length === 0 && !selecting)}
    onclick={() => {
      selecting = !selecting;
      selected = new Set();
      anchor = "";
    }}
  >
    {selecting ? m.library_select_done() : m.library_select()}
  </button>
  <button disabled={busy || !scanCards.length} onclick={() => openSweep(selected)}>
    {m.scan_cards()}
  </button>
  {#if selecting}
    <span role="status">{m.library_selected_count({ count: String(selected.size) })}</span>
    <button
      disabled={busy}
      onclick={() => {
        selected = new Set(ids.slice(0, 500));
      }}
    >
      {matches.length > 500 ? m.library_select_first() : m.library_select_all()}
    </button>
    <button disabled={busy || !selected.size} onclick={() => (selected = new Set())}>
      {m.library_select_clear()}
    </button>
    <button disabled={busy || !selected.size || !!error} onclick={() => void apply("archived")}>
      {m.library_bulk_archive()}
    </button>
    <button disabled={busy || !selected.size || !!error} onclick={() => void apply("library")}>
      {m.library_bulk_restore()}
    </button>
    <p class="help">{m.library_selection_help()}</p>
  {/if}
  {#if selecting}<p class="help">{m.library_archive_notice()}</p>{/if}
  {#if busy}<p role="status">{m.library_bulk_busy()}</p>{/if}
  {#if confirmed}<p role="status">{m.library_bulk_saved()}</p>{/if}
  {#if error}<p role="alert">
      {error === "conflict" ? m.library_bulk_conflict() : m.library_bulk_failed()}
    </p>
    <button disabled={busy} onclick={() => void reload()}>{m.library_bulk_reload()}</button>{/if}
</div>
<div class="library-grid" bind:this={grid}>
  {#each cards as card (card.id)}
    <LibraryCardTile
      {card}
      visibility={annotations.get(card.id)?.visibility ?? "library"}
      favourite={isFavourite(annotations.get(card.id), listeners.get(card.id))}
      stars={listeners.get(card.id)?.stars ?? 0}
      hasNotes={annotations.get(card.id)?.has_notes ?? false}
      matchedTitles={matchedTitles.get(card.id) ?? []}
      stream={streamHealth.get(card.id)}
      selectionMode={selecting}
      selected={selected.has(card.id)}
      selectionDisabled={busy}
      {shownDate}
      ahead={coversAhead}
      onpick={() => pick(card.id)}
      onactivate={(event) => activate(event, card)}
      onopen={() => (selecting ? pick(card.id) : onopen(card))}
    />
  {/each}
</div>

<style>
  .selection-toolbar {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
    align-items: center;
    margin-block: 0.25rem 0.75rem;
  }
  /* The count shares a row with Select, so the covers start higher on a phone. */
  .count {
    flex: 1 1 auto;
    font-size: 0.85rem;
    color: var(--text-secondary);
  }
  button {
    min-height: var(--hit-target);
    padding: 0.4rem 0.7rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
    background: var(--bg-surface);
  }
  button:disabled {
    opacity: 0.55;
  }
  .help {
    flex-basis: 100%;
    font-size: 0.8rem;
    color: var(--text-secondary);
  }
  .library-grid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(100%, 170px), 1fr));
    gap: 1rem;
    align-items: stretch;
  }
  /* Three across on a phone; two when larger text would squeeze a tile's words. */
  @media (max-width: 639px) {
    .library-grid {
      grid-template-columns: repeat(auto-fill, minmax(max(5.6rem, 30%), 1fr));
      gap: 0.5rem;
    }
  }
</style>
