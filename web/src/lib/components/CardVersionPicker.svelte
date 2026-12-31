<script lang="ts">
  import { onDestroy } from "svelte";
  import type { LibraryCard } from "../api/types.gen";
  import { getLibrary, matchingLibraryCards } from "../library";
  import { m } from "../paraglide/messages.js";
  const {
    cardID,
    excluded,
    disabled,
    onlink,
  }: { cardID: string; excluded: string[]; disabled: boolean; onlink: (id: string) => void } =
    $props();
  let cards = $state<LibraryCard[] | null>(null),
    failed = $state(false),
    loading = $state(false);
  let query = $state(""),
    selected = $state("");
  let controller: AbortController | null = null;
  let matches = $derived(
    matchingLibraryCards(cards ?? [], query).filter(
      (c) => c.id !== cardID && !excluded.includes(c.id),
    ),
  );
  let choices = $derived(matches.slice(0, 50));
  let validSelection = $derived(choices.some((c) => c.id === selected));
  async function load() {
    if (loading || cards) return;
    loading = true;
    failed = false;
    const current = new AbortController();
    controller = current;
    const timeout = setTimeout(() => current.abort(), 10000);
    try {
      const library = await getLibrary(false, current.signal);
      if (library.status !== "ready") throw new Error("library_unavailable");
      if (controller === current) cards = library.cards;
    } catch {
      if (controller === current) failed = true;
    } finally {
      clearTimeout(timeout);
      if (controller === current) loading = false;
    }
  }
  onDestroy(() => {
    controller?.abort();
    controller = null;
  });
</script>

<details
  ontoggle={(event) => {
    if (event.currentTarget.open) void load();
  }}
>
  <summary>{m.versions_link_heading()}</summary>
  <p>{m.versions_link_help()}</p>
  {#if loading}<p role="status">{m.relations_working()}</p>{/if}
  {#if failed}<p role="alert">{m.relations_failed()}</p>
    <button type="button" onclick={() => void load()}>{m.library_retry()}</button>{/if}
  {#if cards}
    <label>
      {m.versions_search()}<input
        type="search"
        bind:value={query}
        oninput={() => (selected = "")}
        maxlength="128"
      />
    </label>
    {#if matches.length > 50}<p>{m.versions_refine()}</p>{/if}
    <label>
      {m.versions_choose()}<select
        aria-label={m.versions_choose()}
        bind:value={selected}
        {disabled}
      >
        <option value="">{m.versions_choose()}</option>{#each choices as card (card.id)}<option
            value={card.id}
          >
            {card.title} · {card.kind === "official"
              ? m.card_yoto()
              : card.kind === "myo"
                ? m.library_myo()
                : m.library_other()}
          </option>{/each}
      </select>
    </label>
    <button type="button" disabled={disabled || !validSelection} onclick={() => onlink(selected)}>
      {m.versions_link()}
    </button>
  {/if}
</details>

<style>
  details {
    margin-block: 0.7rem;
  }
  summary {
    cursor: pointer;
    min-height: var(--hit-target);
    padding-block: 0.5rem;
  }
  p {
    color: var(--text-secondary);
    font-size: 0.85rem;
    margin-block: 0.5rem;
  }
  label {
    display: grid;
    gap: 0.3rem;
    margin-block: 0.7rem;
  }
  input,
  select,
  button {
    min-height: var(--hit-target);
    min-width: 0;
    max-width: 100%;
    padding: 0.5rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
    background: var(--bg-surface);
    color: var(--text-primary);
  }
</style>
