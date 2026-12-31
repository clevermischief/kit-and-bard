<script lang="ts">
  import type { ListenerOverview } from "../api/types.gen";
  import type { LibrarySort } from "../library";
  import type { LibraryShow } from "../library-views";
  import { MAX_STARS } from "../listeners";
  import { m } from "../paraglide/messages.js";
  import { getLocale } from "../paraglide/runtime.js";
  import Icon from "./Icon.svelte";

  let {
    query = $bindable(),
    collection = $bindable(),
    kind = $bindable(),
    minStars = $bindable(),
    sort = $bindable(),
    ascending = $bindable(),
    filtersOpen = $bindable(),
    listeners,
    quarantinedCount,
    syncedAt,
    bulkBusy,
    onshuffle,
  }: {
    query: string;
    collection: LibraryShow | "quarantined";
    kind: string;
    minStars: number;
    sort: LibrarySort;
    ascending: boolean;
    filtersOpen: boolean;
    listeners: ListenerOverview | null;
    quarantinedCount: number;
    syncedAt: number;
    bulkBusy: boolean;
    onshuffle: () => void;
  } = $props();

  let searchInput = $state<HTMLInputElement | null>(null);
  // Filters marks itself while it narrows the cards (the order is not a filter).
  let filtered = $derived(kind !== "all" || collection !== "library" || minStars > 0);
  // The order reads the way the chosen sort runs: A to Z, newest first, shortest first.
  let order = $derived(
    sort === "title"
      ? { asc: m.library_order_az(), desc: m.library_order_za() }
      : sort === "duration"
        ? { asc: m.library_order_shortest(), desc: m.library_order_longest() }
        : { asc: m.library_order_oldest(), desc: m.library_order_newest() },
  );
  const dates = new Intl.DateTimeFormat(getLocale(), { dateStyle: "medium", timeStyle: "short" });

  // The search clears with its x button or Escape, and keeps the focus for a new search.
  function clearSearch() {
    query = "";
    searchInput?.focus();
  }

  function clearFilters() {
    kind = "all";
    collection = "library";
    minStars = 0;
  }

  function searchKey(event: KeyboardEvent) {
    if (event.key === "Escape" && query) {
      event.preventDefault();
      event.stopPropagation();
      clearSearch();
    }
  }
</script>

<div class="search-row">
  {#if collection !== "quarantined"}<label class="search">
      <span class="sr-only">{m.library_search()}</span><Icon name="search" /><input
        type="search"
        disabled={bulkBusy}
        bind:value={query}
        bind:this={searchInput}
        onkeydown={searchKey}
        maxlength="200"
        placeholder={m.library_search_hint()}
        aria-label={m.library_search()}
      />
      {#if query}<button
          type="button"
          class="clear"
          aria-label={m.library_search_clear()}
          title={m.library_search_clear()}
          onclick={clearSearch}
        >
          <Icon name="close" />
        </button>{/if}
    </label>{/if}
  <button
    class="filter-toggle"
    class:filtered
    aria-expanded={filtersOpen}
    aria-controls="library-filters"
    onclick={() => (filtersOpen = !filtersOpen)}
  >
    <Icon name="filter" /><span>{m.library_filters()}</span>
  </button>
  {#if filtered}<button
      class="clear-filters"
      disabled={bulkBusy}
      aria-label={m.library_clear_filters()}
      title={m.library_clear_filters()}
      onclick={clearFilters}
    >
      <Icon name="close" /><span>{m.library_clear_filters()}</span>
    </button>{/if}
</div>
<div
  class="filters"
  class:open={filtersOpen}
  class:reviewing={collection === "quarantined"}
  id="library-filters"
>
  <label>
    {m.library_show()}<select
      aria-label={m.library_show()}
      bind:value={collection}
      disabled={bulkBusy}
    >
      <option value="library">{m.library_active()}</option><option value="pinned">
        {m.library_pinned()}
      </option>{#if listeners?.listeners.length}<option value="favourites">
          {m.library_any_favourite()}
        </option>{#each listeners.listeners as listener (listener.id)}<option
            value={`listener:${listener.id}`}
          >
            {m.library_listener_favourites({ name: listener.name })}
          </option>{/each}{/if}<option value="archived">{m.library_archived()}</option><option
        value="all"
      >
        {m.library_all_cards()}
      </option><option value="quarantined">
        {m.library_quarantine_title({ count: String(quarantinedCount) })}
      </option>
    </select>
  </label>
  {#if collection !== "quarantined"}
    <label>
      {m.library_filter()}<select
        aria-label={m.library_filter()}
        bind:value={kind}
        disabled={bulkBusy}
      >
        <option value="all">{m.library_all()}</option><option value="official">
          {m.library_official()}
        </option><option value="myo">{m.library_myo()}</option><option value="other">
          {m.library_other()}
        </option><option value="streams">{m.library_has_streams()}</option>
      </select>
    </label>
    <label>
      {m.library_rating()}<select
        aria-label={m.library_rating()}
        bind:value={minStars}
        disabled={!listeners || bulkBusy}
      >
        <option value={0}>
          {m.library_rating_any()}
        </option>{#each Array.from({ length: MAX_STARS }, (_, index) => MAX_STARS - index) as level (level)}<option
            value={level}
          >
            {m.library_rating_min({ count: String(level) })}
          </option>{/each}
      </select>
    </label>
    <label>
      {m.library_sort()}<select
        aria-label={m.library_sort()}
        bind:value={sort}
        disabled={bulkBusy}
        onchange={() => {
          if (sort === "shuffle") onshuffle();
        }}
      >
        <option value="title">{m.library_title()}</option><option value="added_at">
          {m.library_added()}
        </option><option value="changed_at">{m.library_changed()}</option><option value="played_at">
          {m.library_played()}
        </option><option value="duration">{m.library_duration()}</option><option value="shuffle">
          {m.library_shuffle()}
        </option>
      </select>
    </label>
    {#if sort !== "shuffle"}<label>
        {m.library_order()}<select
          aria-label={m.library_order()}
          disabled={bulkBusy}
          value={ascending ? "asc" : "desc"}
          onchange={(event) => (ascending = event.currentTarget.value === "asc")}
        >
          <option value="asc">{order.asc}</option><option value="desc">{order.desc}</option>
        </select>
      </label>{/if}
  {/if}
  {#if syncedAt > 0}<p class="sync-time">
      {m.library_last_sync({ date: dates.format(syncedAt) })}
    </p>{/if}
</div>

<style>
  button:disabled {
    opacity: 0.5;
  }
  .search-row {
    display: flex;
    gap: 0.5rem;
    margin-bottom: 0.75rem;
  }
  .search {
    position: relative;
    flex: 1;
    display: block;
  }
  .search > :global(svg) {
    position: absolute;
    inset-inline-start: 0.85rem;
    top: 50%;
    transform: translateY(-50%);
    color: var(--text-secondary);
    pointer-events: none;
  }
  .search input {
    padding-inline-start: 2.6rem;
    padding-inline-end: 2.8rem;
    border-radius: 999px;
  }
  .search input::-webkit-search-cancel-button {
    display: none;
  }
  .clear {
    position: absolute;
    inset-inline-end: 0;
    top: 50%;
    transform: translateY(-50%);
    display: grid;
    place-items: center;
    width: var(--hit-target);
    height: var(--hit-target);
    border-radius: 999px;
    color: var(--text-secondary);
  }
  .clear:hover {
    background: var(--bg-surface-raised);
    color: var(--text-primary);
  }
  .filter-toggle {
    display: none;
    align-items: center;
    gap: 0.4rem;
    padding: 0.5rem 0.9rem;
    border: 1px solid var(--border-subtle);
    border-radius: 999px;
    background: var(--bg-surface);
    font-size: 0.9rem;
  }
  .filter-toggle.filtered {
    border-color: var(--accent-kit);
    color: var(--accent-kit);
  }
  .clear-filters {
    display: inline-flex;
    align-items: center;
    gap: 0.35rem;
    padding: 0.5rem 0.9rem;
    border: 1px solid var(--border-subtle);
    border-radius: 999px;
    background: var(--bg-surface);
    font-size: 0.9rem;
    white-space: nowrap;
  }
  .clear-filters:hover {
    background: var(--bg-surface-raised);
  }
  .filters {
    display: flex;
    gap: 0.8rem;
    align-items: end;
    flex-wrap: wrap;
  }
  label {
    display: grid;
    gap: 0.3rem;
    font-size: 0.85rem;
    min-width: 0;
  }
  input,
  select {
    width: 100%;
    min-height: var(--hit-target);
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
    color: var(--text-primary);
    padding: 0.5rem 0.75rem;
  }
  .sync-time {
    font-size: 0.8rem;
    color: var(--text-secondary);
    align-self: center;
  }
  @media (max-width: 639px) {
    .filter-toggle {
      display: inline-flex;
    }
    .clear-filters span {
      display: none;
    }
    .clear-filters {
      min-width: var(--hit-target);
      min-height: var(--hit-target);
      justify-content: center;
      padding: 0.5rem 0.7rem;
    }
    .filters {
      display: none;
      padding: 0.75rem;
      border: 1px solid var(--border-subtle);
      border-radius: var(--radius-md);
      background: var(--bg-surface);
    }
    .filters.open {
      display: grid;
      grid-template-columns: 1fr 1fr;
    }
    .filters.open.reviewing {
      grid-template-columns: 1fr;
    }
    .filters .sync-time {
      grid-column: 1 / -1;
    }
  }
</style>
