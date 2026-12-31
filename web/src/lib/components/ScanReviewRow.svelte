<script lang="ts">
  import type { LibraryCard } from "../api/types.gen";
  import type { ScanRow } from "../card-scan/review";
  import { productLink, shopLink } from "../card-scan/review";
  import { m } from "../paraglide/messages.js";
  let {
    row,
    cards,
    held,
    region,
    onpick,
    onremove,
  }: {
    row: ScanRow;
    cards: LibraryCard[];
    held: ReadonlySet<string>;
    region: string;
    onpick: (id: string) => void;
    onremove: () => void;
  } = $props();
  let search = $state(""),
    includeAuthor = $state(false),
    zoom = $state(false);
  let current = $derived(cards.find((c) => c.id === row.cardID));
  let suggestion = $derived(cards.find((c) => c.id === row.suggestion));
  let candidates = $derived(
    search.trim()
      ? cards
          // An embargoed card is offered only when the camera matched it, never by typing.
          .filter(
            (c) =>
              !held.has(c.id) &&
              (c.title + " " + c.author)
                .toLocaleLowerCase()
                .includes(search.trim().toLocaleLowerCase()),
          )
          .slice(0, 12)
      : cards.filter((c) => row.alternatives.includes(c.id)).slice(0, 4),
  );
  let url = $derived(shopLink(region, row.title, row.author, includeAuthor));
</script>

<article class:matched={!!current}>
  <button
    class="thumb"
    class:large={zoom}
    onclick={() => (zoom = !zoom)}
    aria-label={m.scan_zoom()}
    aria-pressed={zoom}
  >
    <img src={row.crop} alt={m.scan_face_photo()} />
  </button>
  <div class="entry">
    {#if current}<strong>✓ {current.title}</strong>{#if held.has(current.id)}<span>
          {m.scan_embargoed()}
        </span>{/if}{:else if suggestion}<strong>
        {m.scan_suggested({ title: suggestion.title })}
      </strong>
      <button onclick={() => suggestion && onpick(suggestion.id)}>{m.scan_confirm()}</button>
    {:else}<strong>{m.scan_no_match()}</strong>{/if}
    <label>{m.scan_title()}<input maxlength="180" bind:value={row.title} /></label>
    <label>{m.scan_author()}<input maxlength="180" bind:value={row.author} /></label>
    <label>
      {m.scan_quantity()}<input
        type="number"
        min="1"
        max="999"
        value={row.quantity}
        onchange={(e) =>
          (row.quantity = Math.min(
            999,
            Math.max(1, Math.trunc(e.currentTarget.valueAsNumber) || 1),
          ))}
      />
    </label>
    <details>
      <summary>{m.scan_choose_match()}</summary>
      <input
        type="search"
        aria-label={m.library_search()}
        placeholder={m.library_search_hint()}
        bind:value={search}
      />
      {#each candidates as card (card.id)}<button onclick={() => onpick(card.id)}>
          {card.title}{card.author ? " · " + card.author : ""}
        </button>{/each}
      {#if current || suggestion}<button onclick={() => onpick("")}>{m.scan_unlink()}</button>{/if}
    </details>
    <label class="check">
      <input type="checkbox" bind:checked={includeAuthor} />{m.scan_include_author()}
    </label>
    {#if url}<a href={url} target="_blank" rel="noopener noreferrer">{m.scan_shop()} ↗</a>{/if}
    <details>
      <summary>{m.scan_product()}</summary>
      <input type="url" maxlength="500" aria-label={m.scan_product()} bind:value={row.product} />
      {#if row.product && !productLink(row.product)}<p>{m.scan_product_hint()}</p>{/if}
    </details>
    <button onclick={onremove}>{m.scan_remove()}</button>
  </div>
</article>

<style>
  article {
    display: grid;
    grid-template-columns: minmax(4rem, 24%) minmax(0, 1fr);
    gap: 0.75rem;
    border-block-start: 1px solid var(--border-subtle);
    padding-block: 1rem;
  }
  .thumb {
    align-self: start;
    border: 2px dashed var(--border-subtle);
    padding: 0;
  }
  .matched .thumb {
    border: 2px solid var(--status-ok);
  }
  .large {
    grid-column: 1/-1;
    justify-self: center;
  }
  .large img {
    max-height: 55dvh;
  }
  img {
    display: block;
    max-width: 100%;
  }
  .entry,
  details[open] {
    display: grid;
    gap: 0.4rem;
  }
  .entry label {
    display: grid;
    gap: 0.2rem;
  }
  .entry .check {
    display: flex;
    align-items: center;
    gap: 0.5rem;
  }
  button,
  input,
  summary,
  a {
    min-height: var(--hit-target);
  }
  input:not([type="checkbox"]),
  button:not(.thumb) {
    width: 100%;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
    padding: 0.4rem;
  }
  a {
    display: inline-flex;
    align-items: center;
    color: var(--accent-kit);
  }
  p {
    white-space: pre-line;
  }
</style>
