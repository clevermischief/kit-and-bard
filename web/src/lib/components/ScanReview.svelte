<script lang="ts">
  import { SvelteSet } from "svelte/reactivity";
  import type { LibraryCard } from "../api/types.gen";
  import { reviewGroups } from "../card-scan/review-groups";
  import type { ScanRow } from "../card-scan/review";
  import { m } from "../paraglide/messages.js";
  import ScanReviewRow from "./ScanReviewRow.svelte";
  import ScanCardArt from "./ScanCardArt.svelte";
  import Button from "./Button.svelte";
  // The scan review: the photo beside the library cover, a tap to settle a
  // card that looks like more than one, and everything else behind Details.
  let {
    rows,
    cards,
    held,
    region = $bindable(),
    count,
    busy,
    nfc,
    coverEmbargoed = false,
    onpick,
    onnone,
    onremove,
    onuse,
    oncopy,
    oninspect,
    ontakephoto,
    ontap,
  }: {
    rows: ScanRow[];
    cards: LibraryCard[];
    held: ReadonlySet<string>;
    region: string;
    count: number;
    busy: boolean;
    nfc: boolean;
    coverEmbargoed?: boolean;
    onpick: (row: ScanRow, id: string) => void;
    onnone: (row: ScanRow) => void;
    onremove: (row: ScanRow) => void;
    onuse: () => void;
    oncopy: () => void;
    oninspect: (card: LibraryCard, crop: string) => void;
    ontakephoto: (card: LibraryCard) => void;
    ontap: (row: ScanRow) => void;
  } = $props();
  const groups = $derived(reviewGroups(rows, cards));
  // The card whose details are open, by row key.
  let open = $state<number | null>(null);
  const revealed = new SvelteSet<string>();
</script>

{#snippet cover(card: LibraryCard, alt: string)}
  {#if card.cover_url}<img src={card.cover_url} {alt} loading="lazy" />{:else}<span
      class="blank"
      role={alt ? "img" : undefined}
      aria-label={alt || undefined}
    ></span>{/if}
{/snippet}
{#snippet details(row: ScanRow)}
  <button
    class="quiet"
    aria-expanded={open === row.key}
    onclick={() => (open = open === row.key ? null : row.key)}
  >
    {m.scan_details()}
  </button>
{/snippet}
{#snippet editor(row: ScanRow)}
  {#if open === row.key}<div class="editor">
      <ScanReviewRow
        {row}
        {cards}
        {held}
        {region}
        onpick={(id) => onpick(row, id)}
        onremove={() => onremove(row)}
      />
    </div>{/if}
{/snippet}

{#if groups.matched.length}
  <section aria-labelledby="scan-matched">
    <h3 id="scan-matched">{m.scan_matched_heading({ n: groups.matched.length })}</h3>
    <ul class="pairs">
      {#each groups.matched as { row, card } (row.key)}
        {@const masked = coverEmbargoed && held.has(card.id) && !revealed.has(card.id)}
        <li data-scan-row>
          {#if masked}
            <div class="pair"><span class="blank masked">{m.scan_embargoed()}</span></div>
            <p class="title">{m.scan_embargoed()}</p>
            <div class="row-actions">
              <button class="quiet" onclick={() => revealed.add(card.id)}>
                {m.scan_reveal_card()}
              </button>
            </div>
          {:else}
            <div class="pair">
              {#if row.crop}<img src={row.crop} alt={m.scan_face_photo()} />{/if}
              {#if card.cover_url || card.photo_url}<ScanCardArt {card} />{:else}{@render cover(
                  card,
                  m.scan_cover_alt({ title: card.title }),
                )}{/if}
            </div>
            {#if held.has(card.id)}<p class="title">{card.title}</p>
            {:else}<button class="title open-card" onclick={() => oninspect(card, row.crop)}>
                {card.title}
              </button>{/if}
            {#if held.has(card.id)}<p class="tag">{m.scan_embargoed()}</p>{/if}
            <div class="row-actions">
              {@render details(row)}
              {#if card.kind === "myo" && !held.has(card.id)}
                <Button
                  icon="camera"
                  iconOnly
                  label={m.scan_photograph_cover({ title: card.title })}
                  onclick={() => ontakephoto(card)}
                />
              {/if}
            </div>
            {@render editor(row)}
          {/if}
        </li>
      {/each}
    </ul>
  </section>
{/if}

{#if groups.check.length}
  <section aria-labelledby="scan-check">
    <h3 id="scan-check">{m.scan_check_heading({ n: groups.check.length })}</h3>
    {#each groups.check as { row, choices } (row.key)}
      <div class="check" data-scan-row>
        <img class="photo" src={row.crop} alt={m.scan_face_photo()} />
        <div>
          <p>{m.scan_which()}</p>
          <div class="choices">
            {#each choices as card (card.id)}
              <button class="choice" disabled={busy} onclick={() => onpick(row, card.id)}>
                {@render cover(card, "")}<span>{card.title}</span>
              </button>
            {/each}
            <button class="choice none" disabled={busy} onclick={() => onnone(row)}>
              {m.scan_none()}
            </button>
          </div>
          <div class="row-actions">
            {@render details(row)}
            {#if nfc}<button class="quiet" disabled={busy} onclick={() => ontap(row)}>
                {m.scan_tap_identify()}
              </button>{/if}
          </div>
        </div>
      </div>
      {@render editor(row)}
    {/each}
  </section>
{/if}

{#if groups.unknown.length}
  <section aria-labelledby="scan-unknown">
    <h3 id="scan-unknown">{m.scan_unknown_heading({ n: groups.unknown.length })}</h3>
    <ul class="pairs">
      {#each groups.unknown as row (row.key)}
        <li data-scan-row>
          <img class="photo" src={row.crop} alt={m.scan_face_photo()} />
          {#if row.title}<p class="title">{row.title}</p>{/if}
          <div class="row-actions">
            {@render details(row)}
            {#if nfc}<button class="quiet" disabled={busy} onclick={() => ontap(row)}>
                {m.scan_tap_identify()}
              </button>{/if}
          </div>
          {@render editor(row)}
        </li>
      {/each}
    </ul>
  </section>
{/if}

<div class="actions">
  <button class="primary" disabled={busy || !count} onclick={onuse}>
    {m.scan_use_cards({ n: count })}
  </button>
  <button disabled={busy || !rows.length} onclick={oncopy}>{m.scan_copy()}</button>
  <label>
    {m.scan_region()}
    <select bind:value={region}>
      <option value="">{m.scan_choose_region()}</option><option value="eu">EU</option><option
        value="uk"
      >
        UK
      </option><option value="us">US</option>
    </select>
  </label>
</div>

<style>
  section {
    margin-block: 1rem;
  }
  h3 {
    font-size: 1rem;
    margin: 0 0 0.5rem;
  }
  .pairs {
    list-style: none;
    margin: 0;
    padding: 0;
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(min(100%, 9.5rem), 1fr));
    gap: 0.9rem 0.75rem;
  }
  .pair {
    display: grid;
    grid-auto-flow: column;
    grid-auto-columns: minmax(0, 1fr);
    max-width: 16rem;
    gap: 0.25rem;
  }
  .pair > :global(:only-child) {
    max-width: 6rem;
  }
  .row-actions {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: 0.35rem;
  }
  .blank {
    display: block;
    aspect-ratio: 54 / 85;
    border-radius: var(--radius-sm);
    border: 1px dashed var(--border-subtle);
    background: var(--bg-surface);
  }
  .masked {
    display: grid;
    place-items: center;
    padding: 0.5rem;
    text-align: center;
    color: var(--text-secondary);
    font-size: 0.8rem;
    font-weight: 600;
  }
  img {
    display: block;
    width: 100%;
    aspect-ratio: 54 / 85;
    object-fit: cover;
    border-radius: var(--radius-sm);
    background: var(--bg-surface);
  }
  .title {
    margin: 0.3rem 0 0;
    color: var(--text-primary);
    font-size: 0.9rem;
    line-height: 1.25;
    overflow-wrap: anywhere;
  }
  .open-card {
    display: block;
    text-align: start;
    border: 0;
    background: none;
    padding: 0;
    font-weight: 600;
  }
  .tag {
    margin: 0.15rem 0 0;
    color: var(--text-secondary);
    font-size: 0.8rem;
  }
  .check {
    display: grid;
    grid-template-columns: minmax(4rem, 28%) 1fr;
    gap: 0.75rem;
    padding-block: 0.6rem;
    border-block-start: 1px solid var(--border-subtle);
  }
  .check p {
    margin: 0 0 0.4rem;
    color: var(--text-primary);
  }
  .choices {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(4.5rem, 1fr));
    gap: 0.5rem;
  }
  .choice {
    display: grid;
    gap: 0.2rem;
    padding: 0.25rem;
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-sm);
    background: none;
    color: var(--text-primary);
    font-size: 0.75rem;
    text-align: start;
    min-height: var(--hit-target);
  }
  .choice span {
    overflow-wrap: anywhere;
  }
  .none {
    place-content: center;
    text-align: center;
  }
  .editor {
    grid-column: 1 / -1;
  }
  button {
    min-height: var(--hit-target);
    border: 1px solid var(--border-subtle);
    padding: 0.35rem 0.7rem;
    border-radius: var(--radius-sm);
  }
  .quiet {
    margin-top: 0.25rem;
    padding: 0.2rem 0.5rem;
    font-size: 0.85rem;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0.5rem;
    margin-block: 1rem;
  }
  .primary {
    background: var(--accent-kit);
    color: var(--text-on-accent);
    border-color: var(--accent-kit);
    font-weight: 600;
  }
  select {
    min-height: var(--hit-target);
  }
  button:disabled {
    opacity: 0.55;
  }
</style>
