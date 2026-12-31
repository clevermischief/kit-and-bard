<script lang="ts">
  // Picks a key's own cards from the library, in the order they were picked.
  import { matchesSearch, searchTerms } from "../library";
  import type { LibraryCard } from "../api/types.gen";
  import { m } from "../paraglide/messages.js";

  let {
    cards = $bindable(),
    library,
    max,
  }: { cards: string[]; library: LibraryCard[]; max: number } = $props();
  let filter = $state("");
  const id = $props.id();
  const shown = $derived.by(() => {
    const words = searchTerms(filter);
    const matching = words.length
      ? library.filter((card) => matchesSearch(card.title, words))
      : library;
    return matching.slice(0, 200);
  });

  function toggle(card: string, on: boolean) {
    cards = on ? [...cards, card] : cards.filter((item) => item !== card);
  }
</script>

<div class="picker">
  <label for={id}>{m.keys_cards_search()}</label>
  <input {id} type="search" bind:value={filter} autocomplete="off" />
  <p class="hint" role="status">
    {m.keys_cards_chosen({ count: String(cards.length), max: String(max) })}
  </p>
  <ul>
    {#each shown as card (card.id)}
      <li>
        <label class="check">
          <input
            type="checkbox"
            checked={cards.includes(card.id)}
            disabled={!cards.includes(card.id) && cards.length >= max}
            onchange={(event) => toggle(card.id, event.currentTarget.checked)}
          />
          {#if card.cover_url}<img
              src={card.cover_url}
              alt=""
              loading="lazy"
              width="32"
              height="32"
            />{/if}
          <span>{card.title}</span>
        </label>
      </li>
    {/each}
  </ul>
  {#if shown.length === 0}<p class="hint">{m.keys_cards_none()}</p>{/if}
</div>

<style>
  .picker {
    display: grid;
    gap: 0.4rem;
  }
  label {
    font-size: 0.85rem;
  }
  input[type="search"] {
    min-height: var(--hit-target);
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
    padding: 0 0.6rem;
    background: var(--bg-surface);
    color: var(--text-primary);
  }
  ul {
    display: grid;
    gap: 0.15rem;
    list-style: none;
    margin: 0;
    padding: 0;
    max-height: 18rem;
    overflow-y: auto;
  }
  .check {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    min-height: var(--hit-target);
  }
  img {
    width: 2rem;
    height: 2rem;
    object-fit: cover;
    border-radius: var(--radius-sm);
    flex: none;
  }
  .hint {
    color: var(--text-secondary);
    font-size: 0.85rem;
  }
</style>
