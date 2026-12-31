<script lang="ts" generics="T extends PickCard & { title: string }">
  // Picks: four to nine cards, a few of them favourites, and New picks for a fresh set
  // instead of scrolling. The Library, the Quick-Launch drawer and the jukebox page all show
  // this one; tapping a pick is the page's own action.
  import { untrack } from "svelte";
  import {
    favouriteShare,
    favouriteWeights,
    pickCards,
    pickCount,
    REMEMBERED_SETS,
    type FavouriteFacts,
    type PickCard,
  } from "../pick-rules";
  import { m } from "../paraglide/messages.js";
  import ControlButton from "./ControlButton.svelte";
  import Button from "./Button.svelte";
  import Icon from "./Icon.svelte";

  // grid, when given, fills its box with exactly that many covers so nothing scrolls (the
  // jukebox); without it the count fits the dashboard's sheet.
  let {
    pool,
    favourites,
    who,
    label,
    cover,
    disabled = false,
    pending = "",
    grid,
    onpick,
  }: {
    pool: readonly T[];
    favourites: FavouriteFacts;
    who: readonly number[];
    label: (card: T) => string;
    cover: (card: T) => string;
    disabled?: boolean;
    pending?: string;
    grid?: { columns: number; rows: number; tile: number } | undefined;
    onpick: (card: T) => void;
  } = $props();
  let weights = $derived(favouriteWeights(pool, favourites, who));
  let picks = $state<T[]>([]);
  // The last few sets, kept away from while the library has other cards.
  let earlier: string[][] = [];

  function again() {
    const count = grid
      ? grid.columns * grid.rows
      : pickCount(globalThis.innerWidth, globalThis.innerHeight);
    picks = pickCards({
      pool,
      weights,
      count,
      favourites: favouriteShare(count, who.length > 0),
      avoid: new Set(earlier.flat()),
    });
    earlier = [...earlier, picks.map((card) => card.id)].slice(-REMEMBERED_SETS);
  }
  $effect(() => {
    void weights;
    void grid?.columns;
    void grid?.rows;
    untrack(again);
  });
</script>

{#if pool.length === 0}
  <p class="hint">{m.picks_empty()}</p>
{:else}
  <p class="hint">{m.picks_hint()}</p>
  <ul
    aria-live="polite"
    class:fill={grid !== undefined}
    style={grid ? `--columns:${grid.columns};--rows:${grid.rows};--tile:${grid.tile}px` : undefined}
  >
    {#each picks as card (card.id)}
      <li>
        <ControlButton
          tile
          label={label(card)}
          {disabled}
          pending={pending === card.id}
          onactivate={() => onpick(card)}
        >
          {#if cover(card)}<img src={cover(card)} alt="" referrerpolicy="no-referrer" />{:else}<span
              class="no-cover"
              aria-hidden="true"
            >
              <Icon name="music" size="2rem" />
            </span>{/if}
          <span class="title">{card.title}</span>
        </ControlButton>
      </li>
    {/each}
  </ul>
  <div class="again">
    <Button variant="primary" icon="refresh" label={m.picks_new()} {disabled} onclick={again} />
  </div>
{/if}

<style>
  .hint {
    margin-bottom: 0.75rem;
    color: var(--text-secondary);
    font-size: 0.85rem;
  }
  ul {
    list-style: none;
    padding: 0;
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    gap: 0.6rem;
  }
  li {
    display: grid;
    min-width: 0;
  }
  li :global(.tile) {
    height: 100%;
  }
  img,
  .no-cover {
    display: block;
    width: 100%;
    aspect-ratio: 250 / 396;
    object-fit: cover;
    background: var(--bg-surface-raised);
    filter: brightness(var(--art-brightness, 1));
  }
  .no-cover {
    display: grid;
    place-items: center;
    color: var(--text-secondary);
  }
  .title {
    padding: 0.4rem 0.5rem;
    font-size: 0.8rem;
    font-weight: 600;
    line-height: 1.3;
    overflow-wrap: anywhere;
  }
  .again {
    display: flex;
    justify-content: center;
    margin-top: 1rem;
  }
  .fill {
    grid-template-columns: repeat(var(--columns), var(--tile));
    grid-template-rows: repeat(var(--rows), minmax(0, 1fr));
    justify-content: center;
    align-content: center;
    height: 100%;
    min-height: 0;
  }
  .fill li {
    min-height: 0;
  }
  .fill li :global(.tile) {
    display: flex;
    min-height: 0;
  }
  /* The jukebox's picks never scroll, so a title there stops at three lines. */
  .fill .title {
    display: -webkit-box;
    flex: none;
    overflow: hidden;
    -webkit-line-clamp: 3;
    line-clamp: 3;
    -webkit-box-orient: vertical;
  }
  .fill img,
  .fill .no-cover {
    flex: 1 1 0;
    min-height: 0;
    width: 100%;
    aspect-ratio: auto;
    object-fit: contain;
  }
  @media (max-width: 339px) {
    ul {
      grid-template-columns: repeat(2, minmax(0, 1fr));
    }
  }
</style>
