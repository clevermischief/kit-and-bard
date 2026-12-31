<script lang="ts">
  // The picker's search and chips: "All" and each source the service names, as it
  // names them, and the kinds of title in the list. The search runs in the page over
  // titles, series, authors and narrators. The order is of the titles in the list.
  import type { ServiceSource } from "../api/types.gen";
  import { m } from "../paraglide/messages.js";
  import { kindLabel } from "../service-labels";
  import type { ItemSort } from "../service-picker";

  let {
    sources,
    kinds,
    source,
    onsource,
    kind = $bindable(),
    query = $bindable(),
    sorts,
    order,
    onsort,
  }: {
    sources: ServiceSource[];
    kinds: string[];
    source: string;
    onsource: (id: string) => void;
    kind: string;
    query: string;
    sorts: ItemSort[];
    order: ItemSort;
    onsort: (sort: ItemSort) => void;
  } = $props();
  const sortNames: Record<ItemSort, () => string> = {
    newest: m.services_sort_newest,
    oldest: m.services_sort_oldest,
    az: m.services_sort_az,
    za: m.services_sort_za,
  };
</script>

<div class="find">
  <input
    class="search"
    type="search"
    bind:value={query}
    placeholder={m.services_picker_search()}
    aria-label={m.services_picker_search()}
    autocomplete="off"
  />
  <select aria-label={m.services_sort()} bind:value={() => order, (next: ItemSort) => onsort(next)}>
    {#each sorts as option (option)}<option value={option}>{sortNames[option]()}</option>{/each}
  </select>
</div>
{#if sources.length}
  <div class="chips" role="group" aria-label={m.services_picker_sources()}>
    <button type="button" aria-pressed={source === ""} onclick={() => onsource("")}>
      {m.services_filter_all()}
    </button>
    {#each sources as s (s.id)}
      <button type="button" aria-pressed={source === s.id} onclick={() => onsource(s.id)}>
        {#if s.icon_url}<img src={s.icon_url} alt="" loading="lazy" />{/if}{s.name}
      </button>
    {/each}
  </div>
{/if}
{#if kinds.length}
  <div class="chips" role="group" aria-label={m.services_picker_kinds()}>
    <button type="button" aria-pressed={kind === ""} onclick={() => (kind = "")}>
      {m.services_filter_all()}
    </button>
    {#each kinds as k (k)}
      <button type="button" aria-pressed={kind === k} onclick={() => (kind = k)}>
        {kindLabel(k)}
      </button>
    {/each}
  </div>
{/if}

<style>
  .find {
    display: flex;
    flex-wrap: wrap;
    gap: 0.5rem;
  }
  .search,
  select {
    min-height: var(--hit-target);
    min-width: 0;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-md);
    background: var(--bg-surface);
    color: var(--text-primary);
    padding: 0.4rem 0.7rem;
    font-size: 1rem;
  }
  .search {
    flex: 1 1 16rem;
  }
  .chips {
    display: flex;
    gap: 0.35rem;
    overflow-x: auto;
    scrollbar-width: none;
  }
  .chips button {
    display: inline-flex;
    align-items: center;
    gap: 0.4rem;
    flex: none;
    min-height: var(--hit-target);
    padding: 0 0.85rem;
    border: 1px solid var(--border-subtle);
    border-radius: 999px;
    background: var(--bg-surface);
    color: var(--text-primary);
  }
  .chips button[aria-pressed="true"] {
    background: var(--accent-kit);
    border-color: var(--accent-kit);
    color: var(--text-on-accent);
  }
  /* A plate of its own, so an icon in any colour stays clear of the chip, pressed or not. */
  .chips img {
    width: 1.75rem;
    height: 1.75rem;
    margin-inline-start: -0.4rem;
    padding: 0.2rem;
    border-radius: var(--radius-sm);
    background: var(--bg-surface-raised);
    object-fit: contain;
  }
</style>
