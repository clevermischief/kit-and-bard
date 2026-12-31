<script lang="ts">
  import type {
    ServiceConnection,
    ServiceItem,
    ServiceItems,
    ServiceSource,
  } from "../api/types.gen";
  import { m } from "../paraglide/messages.js";
  import {
    PAGE,
    filterItems,
    kindChips,
    sortChoices,
    sortItems,
    sourceChips,
    type ItemSort,
  } from "../service-picker";
  import Button from "./Button.svelte";
  import Notice from "./Notice.svelte";
  import ServicePickerFilters from "./ServicePickerFilters.svelte";
  import ServicePickerRow from "./ServicePickerRow.svelte";

  let {
    service,
    multiple,
    sources,
    all,
    current,
    source,
    kind = $bindable(),
    query = $bindable(),
    sort = $bindable(),
    more = $bindable(),
    loading,
    loadError,
    adding,
    onback,
    onreload,
    onsource,
    onpick,
  }: {
    service: ServiceConnection;
    multiple: boolean;
    sources: ServiceSource[];
    all: ServiceItems | null;
    current: ServiceItems | null;
    source: string;
    kind: string;
    query: string;
    sort: ItemSort;
    more: { view: string; rows: number };
    loading: boolean;
    loadError: string;
    adding: string;
    onback: () => void;
    onreload: () => void;
    onsource: (id: string) => void;
    onpick: (item: ServiceItem) => void;
  } = $props();

  const ofChosenSource = $derived(
    current ? filterItems(current.items, { source, kind: "", query: "" }) : [],
  );
  const kinds = $derived(kindChips(ofChosenSource));
  const sorts = $derived(sortChoices(ofChosenSource));
  // The parent's choice stays for the sources that can follow it; the others go by name.
  const order = $derived<ItemSort>(sorts.includes(sort) ? sort : "az");
  const matching = $derived(
    sortItems(filterItems(ofChosenSource, { source: "", kind, query }), order),
  );
  const view = $derived(JSON.stringify([source, kind, query, order]));
  const shown = $derived(more.view === view ? more.rows : PAGE);
  const rows = $derived(matching.slice(0, shown));
</script>

{#if multiple}
  <div class="from">
    <strong>{service.name}</strong><Button
      variant="quiet"
      icon="previous"
      label={m.services_picker_back()}
      onclick={onback}
    />
  </div>
{/if}
{#if loadError}
  <Notice tone="error">{loadError}</Notice>
  {#if !all}<div>
      <Button icon="refresh" label={m.services_reload()} onclick={onreload} />
    </div>{/if}
{/if}
{#if all}
  <ServicePickerFilters
    sources={sourceChips(sources)}
    {kinds}
    {source}
    {onsource}
    bind:kind
    bind:query
    {sorts}
    {order}
    onsort={(next) => (sort = next)}
  />
  {#if current?.truncated}
    <Notice>
      {!source && sourceChips(sources).length
        ? m.services_picker_truncated_pick({ count: current.items.length })
        : m.services_picker_truncated({ count: current.items.length })}
    </Notice>
  {/if}
  {#if current && matching.length === 0}<p class="hint">
      {current.items.length === 0 ? m.services_picker_empty() : m.services_picker_no_match()}
    </p>{/if}
  <ul class="list">
    {#each rows as item (item.id)}
      <ServicePickerRow
        {item}
        pending={adding === item.id}
        disabled={adding !== ""}
        onpick={() => onpick(item)}
      />
    {/each}
  </ul>
  {#if matching.length > rows.length}<div>
      <Button
        icon="plus"
        label={m.services_picker_more()}
        onclick={() => (more = { view, rows: shown + PAGE })}
      />
    </div>{/if}
{/if}
{#if loading}<p class="hint" role="status">{m.services_picker_loading()}</p>{/if}

<style>
  .hint {
    color: var(--text-secondary);
    font-size: 0.85rem;
  }
  .list {
    display: grid;
    gap: 0.4rem;
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .from {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 0.5rem;
  }
</style>
